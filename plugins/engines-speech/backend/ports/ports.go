// Package ports declares the interfaces the use cases of the plugin share, and the job they pass on.
package ports

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
)

// Recognizer is a loaded model. The recognitions over it are closed before it is.
type Recognizer interface {
	// OpenLive starts the recognition of sound that is still coming, in the language of the code.
	OpenLive(code string) (Live, error)
	// OpenFile starts the recognition of a recording, in the language of the code.
	OpenFile(code string) (File, error)
	Close() error
}

// Live is the recognition of sound that is still coming, one channel at speech.SampleRate.
type Live interface {
	// Push adds sound and returns the phrases that changed.
	Push(sound []float32) ([]speech.Phrase, error)
	// Finish ends the sound and returns the last phrases.
	Finish() ([]speech.Phrase, error)
	Close() error
}

// File is the recognition of a recording, one channel at speech.SampleRate.
type File interface {
	Push(sound []float32) error
	Finish() error
	// ReadPiece returns false where the recognizer needs more sound, and at the end of a finished recording.
	ReadPiece() (speech.Piece, bool, error)
	Close() error
}

// Clock measures the waits of the plugin.
type Clock interface {
	StartTimer(d time.Duration) <-chan time.Time
	// Schedule runs fn once d has passed. The returned stop reports whether it prevented the run.
	Schedule(d time.Duration, fn func()) func() bool
}

// Priority lets a dictation go before the recordings.
type Priority interface {
	// StartDictation makes the recordings wait until the returned function is called.
	StartDictation() func()
	// WaitForDictations returns once no dictation runs.
	WaitForDictations(ctx context.Context) error
}

// Folder is the plugin's folder in the store of a vault.
type Folder interface {
	host.StoreWriter
	Read(ctx context.Context, name string) ([]byte, error)
}
