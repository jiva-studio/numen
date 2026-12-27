package compute

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/jiva-studio/numen/libs/shared/netaddr"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

const (
	// listenModel is the Deepgram model the server is asked for.
	listenModel = "nova-3"
	// anyLanguage asks the model to recognize the languages it knows, switching between them.
	anyLanguage = "multi"
	// switchingEndpointing is the silence in milliseconds that ends an utterance of anyLanguage, the value Deepgram
	// gives for code-switching.
	switchingEndpointing = "100"
	// rawFormat is the media type of samples with no container, which the query of the stream describes.
	rawFormat = "audio/x-raw"
	// closeStream is the message of Deepgram that ends the sound: the server sends the rest of the text and closes.
	closeStream = `{"type":"CloseStream"}`
	// limitReached is the reason of the normal closure of a stream that reached the limit of the account.
	limitReached = "LIMIT_REACHED"
)

// errRawFormat means the samples are of a kind Deepgram is not told how to read.
var errRawFormat = errors.New("the raw samples are not 16-bit little-endian")

// OpenListen opens the streaming recognition of the server at address with the session of token, for sound of the
// media type and the language of stream. A refused session is session.ErrUnauthenticated, a reached limit a
// session.LimitReachedError and a server that does not answer session.ErrUnreachable.
func (s *Server) OpenListen(ctx context.Context, address, token string, stream dictation.Stream) (ports.ListenStream, error) {
	destination, err := getListenEndpoint(address, stream)
	if err != nil {
		return nil, err
	}
	conn, response, err := websocket.Dial(ctx, destination, &websocket.DialOptions{
		HTTPClient: s.http,
		HTTPHeader: http.Header{"Authorization": {"Bearer " + token}},
	})
	// gomutants:disable-next-line BRANCH_IF reason="closing the body of the upgrade answer only gives the connection back; what the caller gets is the same"
	if response != nil && response.Body != nil {
		defer closeBody(response.Body)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if response == nil || response.StatusCode == http.StatusSwitchingProtocols {
			return nil, errors.Join(session.ErrUnreachable, err)
		}
		return nil, readStatus(response)
	}
	return &listenConn{conn: conn}, nil
}

func getListenEndpoint(address string, stream dictation.Stream) (string, error) {
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "https" && (parsed.Scheme != "http" || !netaddr.IsLoopbackHost(parsed.Hostname()))) {
		return "", session.ErrInsecureAddress
	}
	query, err := getStreamQuery(stream)
	if err != nil {
		return "", err
	}
	parsed.Fragment, parsed.RawPath = "", ""
	parsed.Path = strings.TrimSuffix(parsed.Path, "/") + listenPath
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func getStreamQuery(stream dictation.Stream) (url.Values, error) {
	query := url.Values{"model": {listenModel}, "interim_results": {listenQueryTrue}, "smart_format": {listenQueryTrue}, "language": {anyLanguage}}
	if stream.Language != "" {
		query.Set("language", stream.Language)
	}
	if query.Get("language") == anyLanguage {
		query.Set("endpointing", switchingEndpointing)
	}
	mediaType, params, err := mime.ParseMediaType(stream.Format)
	if err != nil {
		return nil, errors.Join(dictation.ErrUnsupportedFormat, err)
	}
	if mediaType != rawFormat {
		return query, nil
	}
	if params["format"] != "S16LE" || params["rate"] == "" {
		return nil, errors.Join(dictation.ErrUnsupportedFormat, errRawFormat)
	}
	query.Set("encoding", "linear16")
	query.Set("sample_rate", params["rate"])
	query.Set("channels", cmp.Or(params["channels"], "1"))
	return query, nil
}

// listenConn is an open WebSocket of the recognition.
type listenConn struct {
	conn *websocket.Conn
}

type listenMessage struct {
	Type    string `json:"type"`
	IsFinal bool   `json:"is_final"`
	Channel struct {
		Alternatives []struct {
			Transcript string `json:"transcript"`
		} `json:"alternatives"`
	} `json:"channel"`
}

func (l *listenConn) Send(ctx context.Context, chunk []byte) error {
	if err := l.conn.Write(ctx, websocket.MessageBinary, chunk); err != nil {
		return readStreamError(ctx, err)
	}
	return nil
}

func (l *listenConn) Finish(ctx context.Context) error {
	if err := l.conn.Write(ctx, websocket.MessageText, []byte(closeStream)); err != nil {
		return readStreamError(ctx, err)
	}
	return nil
}

// Receive returns the transcript of the next Results message of Deepgram; its other messages carry no text. A stream
// the server closed at the limit of the account ends with session.LimitReachedError.
func (l *listenConn) Receive(ctx context.Context) (dictation.Transcript, error) {
	for {
		kind, data, err := l.conn.Read(ctx)
		if err != nil {
			return dictation.Transcript{}, readCloseError(ctx, err)
		}
		var message listenMessage
		if kind != websocket.MessageText || json.Unmarshal(data, &message) != nil || message.Type != "Results" {
			continue
		}
		var text string
		if alternatives := message.Channel.Alternatives; len(alternatives) > 0 {
			text = alternatives[0].Transcript
		}
		return dictation.Transcript{Text: text, IsFinal: message.IsFinal}, nil
	}
}

func (l *listenConn) Close() error {
	return l.conn.CloseNow()
}

func readCloseError(ctx context.Context, err error) error {
	closed, isClosed := errors.AsType[websocket.CloseError](err)
	switch {
	case !isClosed || closed.Code != websocket.StatusNormalClosure:
		return readStreamError(ctx, err)
	case closed.Reason == limitReached:
		return session.LimitReachedError{Until: time.Time{}, IsFreeUsePaused: false}
	}
	return io.EOF
}

func readStreamError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return errors.Join(session.ErrUnreachable, fmt.Errorf("the recognition of the Compute server: %w", err))
}
