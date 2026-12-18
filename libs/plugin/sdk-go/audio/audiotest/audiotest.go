// Package audiotest is a host that serves the audio sessions a test writes, for the tests of a plugin that reads
// them.
package audiotest

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/audio"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const pluginToken = "plugin-token"

// maxWaitingChunks bounds the chunks a session holds before they are read; a test writes fewer.
const maxWaitingChunks = 256

var errNoSession = errors.New("the host holds no such audio session")

// Host serves HostAudioService on a loopback port for as long as the test runs.
type Host struct {
	port    string
	service *service
}

type session struct {
	format string
	chunks chan []byte
}

type service struct {
	numenv1connect.UnimplementedHostAudioServiceHandler

	mu       sync.Mutex
	sessions map[string]*session
}

func (s *service) ReadAudio(
	ctx context.Context, req *connect.Request[v1.ReadAudioRequest], stream *connect.ServerStream[v1.ReadAudioResponse],
) error {
	s.mu.Lock()
	open, isOpen := s.sessions[req.Msg.GetSourceId()]
	s.mu.Unlock()
	if !isOpen {
		return connect.NewError(connect.CodeNotFound, errNoSession)
	}
	for {
		select {
		case chunk, isWritten := <-open.chunks:
			if !isWritten {
				return nil
			}
			if err := stream.Send(&v1.ReadAudioResponse{Chunk: chunk, Format: open.format}); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// NewHost starts the host and stops it when the test ends.
func NewHost(t *testing.T) *Host {
	t.Helper()
	host := &Host{service: &service{sessions: map[string]*session{}}}
	_, handler := numenv1connect.NewHostAudioServiceHandler(host.service)
	served := httptest.NewServer(server.RequireToken(pluginToken, handler))
	t.Cleanup(served.Close)
	address, err := url.Parse(served.URL)
	if err != nil {
		t.Fatal(err)
	}
	host.port = address.Port()
	return host
}

// NewClient returns a client of the plugin that reads the sessions of this host.
func (h *Host) NewClient(t *testing.T) *audio.Client {
	t.Helper()
	endpoint, err := hostcall.ReadVars(map[string]string{hostcall.HostPortEnv: h.port, hostcall.PluginTokenEnv: pluginToken})
	if err != nil {
		t.Fatal(err)
	}
	return audio.NewClient(endpoint)
}

// OpenSession opens the session under the id, with the media type of its chunks.
func (h *Host) OpenSession(sourceID, format string) {
	h.service.mu.Lock()
	defer h.service.mu.Unlock()
	h.service.sessions[sourceID] = &session{format: format, chunks: make(chan []byte, maxWaitingChunks)}
}

// WriteAudio adds the chunk to the session, after the chunks written before it.
func (h *Host) WriteAudio(sourceID string, chunk []byte) {
	h.service.mu.Lock()
	defer h.service.mu.Unlock()
	h.service.sessions[sourceID].chunks <- chunk
}

// CloseSession ends the session once its chunks are read.
func (h *Host) CloseSession(sourceID string) {
	h.service.mu.Lock()
	defer h.service.mu.Unlock()
	close(h.service.sessions[sourceID].chunks)
}
