package recognize

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// Files reads the files of the vaults known to the host.
type Files interface {
	ReadFile(ctx context.Context, vault domain.VaultID, path string) ([]byte, error)
}

// Vault is where a transcription of one vault is kept: its state in the plugin's folder, and its transcript in the text
// versions.
type Vault struct {
	Folder ports.Folder
	Texts  host.TextVersions
}

// Format is the content of the file kept beside a transcript that has not ended, and the selector of a segment of it.
type Format interface {
	ParseState(raw []byte) (transcript.State, error)
	EncodeState(state transcript.State) ([]byte, error)
	// EncodeSelector returns the selector of the span between two milliseconds of the recording.
	EncodeSelector(from, to int) (domain.Selector, error)
}

// Models opens the models of the languages.
type Models interface {
	// Wait returns once the files of the model are on this device.
	Wait(ctx context.Context, spoken language.Language) error
	// Use returns the model of the language and the function that ends its use.
	Use(ctx context.Context, spoken language.Language) (ports.Recognizer, func(), error)
}

// Recording is the sound of an open recording, one channel at speech.SampleRate.
type Recording interface {
	// GetDuration returns the length in milliseconds, zero where the recording does not tell it.
	GetDuration() int
	// Read returns the next sound, and io.EOF after the last. The sound is valid until the next call.
	Read() ([]float32, error)
}

// OpenRecording reads the header of a recording.
type OpenRecording func(raw []byte) (Recording, error)

// Tasks shows the person what a transcription does.
type Tasks interface {
	ShowQueued(ctx context.Context, job ports.Job)
	ShowDownload(ctx context.Context, job ports.Job)
	// ShowProgress shows how many milliseconds of the recording are transcribed.
	ShowProgress(ctx context.Context, job ports.Job, reached, length int)
}
