// Package transcribe transcribes a recording on the Compute server with the session of this device.
package transcribe

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/recording"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
)

// Deps are what the transcription needs.
type Deps struct {
	Sessions ports.Sessions
	Server   ports.Transcriber
	IDs      ports.RequestIDs
}

// Transcribe transcribes recordings.
type Transcribe struct {
	deps Deps
}

// New returns the transcription over the dependencies.
func New(deps Deps) *Transcribe {
	return &Transcribe{deps: deps}
}

// Execute returns the transcript of the WAV file audio in the language, empty for the server to detect it. It
// returns recording.ErrNotWAV for anything but a WAV file and recording.ErrTooLong for one that lasts longer than
// limit, zero being no limit, and sends neither. A server that refused the token gets the recording once more,
// under the same request id, after a sign-in.
func (u *Transcribe) Execute(ctx context.Context, audio []byte, language string, limit time.Duration) (recording.Transcript, error) {
	if err := recording.CheckLength(audio, limit); err != nil {
		return recording.Transcript{}, err
	}
	one := recording.Recording{RequestID: u.deps.IDs.NewRequestID(), Audio: audio, Language: language}
	token, err := u.deps.Sessions.GetToken(ctx)
	if err != nil {
		return recording.Transcript{}, err
	}
	transcript, err := u.deps.Server.TranscribeFile(ctx, token, one)
	if !errors.Is(err, session.ErrUnauthenticated) {
		return transcript, err
	}
	if err := u.deps.Sessions.Refresh(ctx, token); err != nil {
		return recording.Transcript{}, err
	}
	if token, err = u.deps.Sessions.GetToken(ctx); err != nil {
		return recording.Transcript{}, err
	}
	return u.deps.Server.TranscribeFile(ctx, token, one)
}
