package limitnotice

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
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
