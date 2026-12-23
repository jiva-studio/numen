package limitnotice

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/web"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

// SpeechServer is the transcription service of the Compute server that keeps the health item of the limit.
type SpeechServer struct {
	server ports.SpeechServer
	limits *Notice
}

// NewSpeechServer returns server with its answers given to limits.
func NewSpeechServer(server ports.SpeechServer, limits *Notice) SpeechServer {
	return SpeechServer{server: server, limits: limits}
}

// TranscribeRecording sends the recording and reports or clears the limit by the answer.
func (s SpeechServer) TranscribeRecording(ctx context.Context, address, token string, recording transcript.Recording) ([]transcript.Cue, error) {
	cues, err := s.server.TranscribeRecording(ctx, address, token, recording)
	s.limits.Update(ctx, err)
	return cues, err
}

// Listener is the speech recognition of the Compute server that keeps the health item of the limit.
type Listener struct {
	server ports.Listener
	limits *Notice
}

// NewListener returns server with its answers given to limits.
func NewListener(server ports.Listener, limits *Notice) Listener {
	return Listener{server: server, limits: limits}
}

// OpenListen opens the recognition and reports or clears the limit by the answer.
func (l Listener) OpenListen(ctx context.Context, address, token string, stream dictation.Stream) (ports.ListenStream, error) {
	listening, err := l.server.OpenListen(ctx, address, token, stream)
	l.limits.Update(ctx, err)
	return listening, err
}

// WebServer is the search of the web and the reading of pages of the Compute server that keeps the health item of the
// limit.
type WebServer struct {
	server ports.WebServer
	limits *Notice
}

// NewWebServer returns server with its answers given to limits.
func NewWebServer(server ports.WebServer, limits *Notice) WebServer {
	return WebServer{server: server, limits: limits}
}

// SearchWeb runs the search and reports or clears the limit by the answer.
func (w WebServer) SearchWeb(ctx context.Context, address, token string, search web.Search) ([]web.Result, error) {
	results, err := w.server.SearchWeb(ctx, address, token, search)
	w.limits.Update(ctx, err)
	return results, err
}

// FetchPage reads the page and reports or clears the limit by the answer.
func (w WebServer) FetchPage(ctx context.Context, address, token, pageURL string) (web.Page, error) {
	page, err := w.server.FetchPage(ctx, address, token, pageURL)
	w.limits.Update(ctx, err)
	return page, err
}
