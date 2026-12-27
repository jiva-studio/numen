// Package audioinput is the audio a platform records into the sessions of the core, outside the window protocol:
// the phone hands the chunks of its microphone over its native bindings.
package audioinput

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/audio"
	audiousecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/audio"
)

// Input opens, writes and closes the audio sessions of the core for a platform.
type Input struct {
	sessions *audiousecase.Sessions
}

// NewInput returns the input over the use case.
func NewInput(sessions *audiousecase.Sessions) *Input {
	return &Input{sessions: sessions}
}

// OpenAudio opens a session whose chunks have the media type and returns its id.
func (i *Input) OpenAudio(format string) string { return i.sessions.ExecuteOpen(audio.Format(format)) }

// WriteAudio adds the chunk to the session.
func (i *Input) WriteAudio(id string, chunk []byte) error { return i.sessions.ExecuteWrite(id, chunk) }

// CloseAudio closes the session.
func (i *Input) CloseAudio(id string) { i.sessions.ExecuteClose(id) }

// DiscardAudio closes the session and releases its sound.
func (i *Input) DiscardAudio(id string) { i.sessions.ExecuteDiscard(id) }

// CloseAllAudio closes every session.
func (i *Input) CloseAllAudio() { i.sessions.ExecuteCloseAll() }
