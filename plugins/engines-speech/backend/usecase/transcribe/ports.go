package transcribe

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
	// GetShownVaultID returns the vault the window of the host shows.
	GetShownVaultID(ctx context.Context) (domain.VaultID, error)
}

// Folder is the plugin's folder in the store of a vault, as the transcripts use it.
type Folder interface {
	host.StoreWriter
	Read(ctx context.Context, name string) ([]byte, error)
}

// Vault is where the transcripts of one vault are kept: the plugin's folder in its store and its text versions.
type Vault struct {
	Folder Folder
	Texts  host.TextVersions
}

// Format is the content of the files the plugin keeps beside a transcript, and the selector of a segment of it.
type Format interface {
	ParseState(raw []byte) (transcript.State, error)
	EncodeState(state transcript.State) ([]byte, error)
	// EncodeSelector returns the selector of the span between two milliseconds of the recording.
	EncodeSelector(from, to int) (domain.Selector, error)
	// ParseRequests returns the requests the content keeps, by the path of the recording.
	ParseRequests(raw []byte) (map[string]transcript.Request, error)
	EncodeRequests(requests map[string]transcript.Request) ([]byte, error)
}

// Models opens the models of the languages.
type Models interface {
	// Check returns nil where the model of the language can be opened now.
	Check(ctx context.Context, spoken language.Language) error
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

// Deps are what the transcriptions need.
type Deps struct {
	Files         Files
	GetVault      func(domain.VaultID) Vault
	Queue         host.Queue
	Format        Format
	Models        Models
	OpenRecording OpenRecording
	Priority      ports.Priority
	// GetLanguage returns the tag of the language of the speech.
	GetLanguage func() string
	// NotifyRunEnd is called in the goroutine of each run after another run can claim the recording, and Close waits for it.
	NotifyRunEnd func(ctx context.Context, vault domain.VaultID, path string)
	// Report receives the failures of the background work.
	Report func(what string, err error)
}
