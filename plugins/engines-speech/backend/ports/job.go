package ports

import (
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
)

// ErrNoModel ends a job whose model could not be downloaded.
var ErrNoModel = errors.New("the speech model could not be downloaded")

// ErrModelMissing is a model that is not on this device yet. Its download runs.
var ErrModelMissing = errors.New("the speech model is downloading")

// Origin is why a job began.
type Origin int

const (
	// ByPerson is a job a person or the agent asked for.
	ByPerson Origin = iota + 1
	// Resumed is a job asked for in an earlier process of the plugin.
	Resumed
	// Automatic is a job the plugin started on its own.
	Automatic
)

// Job is the transcription of one recording.
type Job struct {
	Vault  domain.VaultID
	Path   string
	Spoken language.Language
	Origin Origin
}

// GetTaskID returns the id of the task that shows the transcription of the recording.
func (j Job) GetTaskID() string {
	return "speech-transcription:" + string(j.Vault) + ":" + j.Path
}
