package fakecompute

import (
	"context"
	"net/http"
	"net/url"
	"slices"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Transcript is a text the fake sends as a Results message of Deepgram. After one that IsLast the fake closes the
// recognition, as Deepgram does when it ends a stream before the sound has ended.
type Transcript struct {
	Text    string
	IsFinal bool
	IsLast  bool
}

// ListenStream is what one recognition with the accepted bearer sent: its query, its sound and its text messages.
type ListenStream struct {
	Query url.Values
	Audio []byte
	Texts []string
}

// SetTranscripts sets the texts the next recognitions send, in order: one after each chunk of sound while some
// are left, and the rest once the sound has ended.
func (s *Server) SetTranscripts(transcripts ...Transcript) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.transcripts = slices.Clone(transcripts)
}

// ListListenStreams returns the recognitions that carried the accepted bearer, in order.
func (s *Server) ListListenStreams() []ListenStream {
	s.mu.Lock()
	defer s.mu.Unlock()
	streams := make([]ListenStream, len(s.streams))
	for i, one := range s.streams {
		streams[i] = ListenStream{Query: one.Query, Audio: slices.Clone(one.Audio), Texts: slices.Clone(one.Texts)}
	}
	return streams
}

func (s *Server) serveListenStream(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if r.Header.Get("Authorization") != "Bearer "+s.token {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, "no live session")
		return
	}
	if s.used >= s.limit {
		code := s.limitCode
		s.mu.Unlock()
		writeLimit(w, code)
		return
	}
	index := len(s.streams)
	s.streams = append(s.streams, ListenStream{Query: r.URL.Query(), Audio: nil, Texts: nil})
	left := slices.Clone(s.transcripts)
	s.mu.Unlock()
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer closeConn(conn)
	s.answerListenStream(r.Context(), conn, index, left)
}

func (s *Server) answerListenStream(ctx context.Context, conn *websocket.Conn, index int, left []Transcript) {
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		s.record(index, kind, data)
		if kind == websocket.MessageText {
			s.finishListen(ctx, conn, left)
			return
		}
		if len(left) > 0 {
			// gomutants:disable-next-line BRANCH_IF reason="a failed write means the connection is gone, so the writes and the close that follow it fail too and nothing more reaches the client"
			if writeResults(ctx, conn, left[0]) != nil {
				return
			}
			if left[0].IsLast {
				closeNormally(conn)
				return
			}
			left = left[1:]
		}
	}
}

func (s *Server) record(index int, kind websocket.MessageType, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == websocket.MessageBinary {
		s.streams[index].Audio = append(s.streams[index].Audio, data...)
		return
	}
	s.streams[index].Texts = append(s.streams[index].Texts, string(data))
}

func (s *Server) finishListen(ctx context.Context, conn *websocket.Conn, left []Transcript) {
	for _, heard := range left {
		// gomutants:disable-next-line BRANCH_IF reason="a failed write means the connection is gone, so the writes and the close that follow it fail too and nothing more reaches the client"
		if writeResults(ctx, conn, heard) != nil {
			return
		}
	}
	// gomutants:disable-next-line BRANCH_IF reason="a failed write means the connection is gone, so the writes and the close that follow it fail too and nothing more reaches the client"
	if wsjson.Write(ctx, conn, map[string]any{messageType: "Metadata", "request_id": "fakecompute", "duration": 1.5, "channels": 1}) != nil {
		return
	}
	closeNormally(conn)
}

func closeNormally(conn *websocket.Conn) {
	// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="the branch returns where the function ends, so skipping it or inverting its condition ends the function at the same point"
	if err := conn.Close(websocket.StatusNormalClosure, ""); err != nil {
		return
	}
}

// messageType is the key of a message of Deepgram that names its kind.
const messageType = "type"

func writeResults(ctx context.Context, conn *websocket.Conn, heard Transcript) error {
	return wsjson.Write(ctx, conn, map[string]any{
		messageType: "Results", "is_final": heard.IsFinal, "speech_final": heard.IsFinal,
		"channel": map[string]any{"alternatives": []map[string]any{{"transcript": heard.Text, "confidence": 0.98}}},
	})
}

func closeConn(conn *websocket.Conn) {
	// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="the branch returns where the function ends, so skipping it or inverting its condition ends the function at the same point"
	if err := conn.CloseNow(); err != nil {
		return
	}
}
