// Package audio lets a plugin with the permission audio:read read an audio session of the core: the sound a window
// writes while a call routed to the plugin names the session. The core refuses the session to every other plugin.
package audio

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// ErrNoSession means the host holds no such session.
var ErrNoSession = errors.New("the host holds no such audio session")

// ErrNotRouted means the host refuses the session to this plugin: no call routed to the plugin names it.
var ErrNotRouted = errors.New("the audio session is not routed to this plugin")

// Chunk is a piece of the sound of a session, as the window wrote it, and the media type of the session, such as
// audio/x-raw;format=S16LE;rate=16000;channels=1.
type Chunk struct {
	Data   []byte
	Format string
}

// Client reads the audio sessions of the host.
type Client struct {
	rpc numenv1connect.HostAudioServiceClient
}

// NewClient returns the client of the host at the endpoint, sending its calls with the default HTTP client.
func NewClient(endpoint hostcall.Endpoint) *Client {
	return &Client{rpc: numenv1connect.NewHostAudioServiceClient(transport.GetHTTPClient(), endpoint.BaseURL, transport.BuildOptions(endpoint)...)}
}

// ReadAudio streams the chunks of the session from the first one not yet read. The caller closes the stream.
func (c *Client) ReadAudio(ctx context.Context, sourceID string) (*Stream, error) {
	stream, err := c.rpc.ReadAudio(ctx, connect.NewRequest(&v1.ReadAudioRequest{SourceId: sourceID}))
	if err != nil {
		return nil, readError(sourceID, err)
	}
	return &Stream{stream: stream, sourceID: sourceID}, nil
}

// Stream is the chunks of one session. A reader calls Next until it returns false, then reads Err.
type Stream struct {
	stream   *connect.ServerStreamForClient[v1.ReadAudioResponse]
	sourceID string
	chunk    Chunk
}

// Next moves to the next chunk. It returns false once the session is closed and read, and on an error.
func (s *Stream) Next() bool {
	if !s.stream.Receive() {
		return false
	}
	s.chunk = Chunk{Data: s.stream.Msg().GetChunk(), Format: s.stream.Msg().GetFormat()}
	return true
}

// Chunk is the chunk Next moved to.
func (s *Stream) Chunk() Chunk { return s.chunk }

// Err returns nil when the session was closed and every chunk read, and else why the stream ended: ErrNoSession,
// ErrNotRouted, or another error of the host or of the context.
func (s *Stream) Err() error {
	if err := s.stream.Err(); err != nil {
		return readError(s.sourceID, err)
	}
	return nil
}

// Close ends the stream.
func (s *Stream) Close() error { return s.stream.Close() }

func readError(sourceID string, err error) error {
	code := connect.CodeOf(err)
	if code == connect.CodeNotFound {
		err = errors.Join(ErrNoSession, err)
	}
	if code == connect.CodePermissionDenied {
		err = errors.Join(ErrNotRouted, err)
	}
	return fmt.Errorf("audio: read %s: %w", sourceID, err)
}
