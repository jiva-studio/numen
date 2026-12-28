// Package feedruns starts the transcriptions that follow the changes of the files of a vault.
package feedruns

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

// Runs starts the transcriptions the follower asks for as work the plugin started on its own.
type Runs struct {
	transcriber *transcribe.Transcriber
}

// New returns the runs of transcriber.
func New(transcriber *transcribe.Transcriber) Runs {
	return Runs{transcriber: transcriber}
}

// Start begins the transcription of the recording at path and returns its state. It calls retry when a run that
// waited did not reach the recording.
func (r Runs) Start(ctx context.Context, vault domain.VaultID, path string, retry func()) (feed.State, error) {
	state, err := r.transcriber.StartInBackground(ctx, vault, path, retry)
	if err != nil {
		return 0, err
	}
	switch state {
	case transcribe.StateDone:
		return feed.StateDone, nil
	case transcribe.StateRunning:
		return feed.StateRunning, nil
	case transcribe.StateStarted:
	}
	return feed.StateStarted, nil
}

// IsRunning reports whether the recording at path is being transcribed or waits for its turn.
func (r Runs) IsRunning(_ context.Context, vault domain.VaultID, path string) (bool, error) {
	return r.transcriber.IsRunning(vault, path), nil
}
