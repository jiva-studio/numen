package core

import (
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audioinput"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/audio"
)

// errNotRunning is a call that needs the core while it is not running.
var errNotRunning = errors.New("the core is not running")

// Audio is the audio sessions of the core for the sound the phone records. The platform hands the chunks over its
// native bindings, outside the page.
type Audio struct {
	core *Core
}

// GetAudio returns the sessions of the core this Core runs, valid across Stop and Start.
func (c *Core) GetAudio() *Audio { return &Audio{core: c} }

// Open opens an audio session for the sound the phone records: 16-bit little-endian samples of one channel at
// sampleRate a second. It returns the id a dictation names the session by.
func (a *Audio) Open(sampleRate int) (string, error) {
	input := a.getInput()
	if input == nil {
		return "", errNotRunning
	}
	return input.OpenAudio(fmt.Sprintf("audio/x-raw;format=S16LE;rate=%d;channels=1", sampleRate)), nil
}

// Write adds a chunk of sound to an open session and returns false when the session has ended.
func (a *Audio) Write(id string, chunk []byte) (bool, error) {
	input := a.getInput()
	if input == nil {
		return false, errNotRunning
	}
	err := input.WriteAudio(id, chunk)
	if errors.Is(err, audio.ErrNoSession) {
		return false, nil
	}
	// gomutants:disable-next-line RETURN_TRUE,RETURN_ERROR_NIL reason="the sessions answer a write with nil or ErrNoSession alone, so err is nil when this line runs"
	return err == nil, err
}

// Close ends the session: the dictation that reads it gets the sound still held, then the end. A core that is not
// running holds no session.
func (a *Audio) Close(id string) {
	if input := a.getInput(); input != nil {
		input.CloseAudio(id)
	}
}

// Discard closes the session and releases its sound.
func (a *Audio) Discard(id string) {
	if input := a.getInput(); input != nil {
		input.DiscardAudio(id)
	}
}

func (a *Audio) getInput() *audioinput.Input {
	a.core.mu.Lock()
	defer a.core.mu.Unlock()
	if a.core.running == nil {
		return nil
	}
	return a.core.running.audio
}
