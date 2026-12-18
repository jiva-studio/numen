package audio

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/audio"
)

// SessionReader reads a session for the plugin it is routed to.
type SessionReader interface {
	// Read sends the chunks of the session as they are written until it is closed, while it is routed to the plugin.
	Read(ctx context.Context, pluginID, id string, send func(audio.Chunk) error) error
}

// ReadAudio streams the sound of a session to the plugin the core routed the call that names it to.
type ReadAudio struct {
	sessions SessionReader
}

// NewReadAudio returns the use case over the sessions.
func NewReadAudio(sessions SessionReader) *ReadAudio {
	return &ReadAudio{sessions: sessions}
}

// Execute sends the chunks of the session to send from the first one, and returns nil once the session is closed and
// every chunk is sent. It returns audio.ErrNoSession for a session the core does not hold, audio.ErrNotRouted for a
// session routed to another plugin or to none, also once the core routes it away during the read, the error of send
// and the error of the context.
func (u *ReadAudio) Execute(ctx context.Context, pluginID, id string, send func(audio.Chunk) error) error {
	return u.sessions.Read(ctx, pluginID, id, send)
}
