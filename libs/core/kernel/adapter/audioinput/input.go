// Package audioinput is the audio a platform records into the sessions of the core, outside the window protocol:
// the phone hands the chunks of its microphone over its native bindings.
package audioinput

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/audio"
	audiousecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/audio"
)

// Input opens, writes and closes the audio sessions of the core for a platform.
type Input struct {
	open     *audiousecase.OpenAudio
	write    *audiousecase.WriteAudio
	close    *audiousecase.CloseAudio
	closeAll *audiousecase.CloseAllAudio
}

// NewInput returns the input over the use cases.
func NewInput(open *audiousecase.OpenAudio, write *audiousecase.WriteAudio, closeOne *audiousecase.CloseAudio, closeAll *audiousecase.CloseAllAudio) *Input {
	return &Input{open: open, write: write, close: closeOne, closeAll: closeAll}
}

// OpenAudio opens a session whose chunks have the media type and returns its id.
func (i *Input) OpenAudio(format string) string { return i.open.Execute(audio.Format(format)) }

// WriteAudio adds the chunk to the session.
func (i *Input) WriteAudio(id string, chunk []byte) error { return i.write.Execute(id, chunk) }

// CloseAudio closes the session.
func (i *Input) CloseAudio(id string) { i.close.Execute(id) }

// DiscardAudio closes the session and releases its sound.
func (i *Input) DiscardAudio(id string) { i.close.Discard(id) }

// CloseAllAudio closes every session.
func (i *Input) CloseAllAudio() { i.closeAll.Execute() }
