package audio

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/audio"
)

// SessionWriter opens the sessions a window writes and ends them.
type SessionWriter interface {
	// Open opens a session whose chunks have the media type and returns its id, which no other session has.
	Open(format audio.Format) string
	// Write adds the chunk after the chunks written before it, or fails with audio.ErrNoSession.
	Write(id string, chunk []byte) error
	// Close ends the writes of the session while its unread sound stays readable; one that is not open is already closed.
	Close(id string)
	// Drop releases the session and its sound.
	Drop(id string)
	// CloseAll ends the reads of every session and forgets the sessions.
	CloseAll()
}

// SessionReader reads a session for the plugin it is routed to.
type SessionReader interface {
	// Read sends the chunks of the session as they are written until it is closed, while it is routed to the plugin.
	Read(ctx context.Context, pluginID, id string, send func(audio.Chunk) error) error
}

// Sessions is the use case of the audio sessions: a window opens, writes and closes a session, and the plugin the
// core routed the call that names it to reads it.
type Sessions struct {
	writer SessionWriter
	reader SessionReader
}

// NewSessions returns the use case over the sessions.
func NewSessions(writer SessionWriter, reader SessionReader) *Sessions {
	return &Sessions{writer: writer, reader: reader}
}

// ExecuteOpen opens a session whose chunks have the media type, such as
// audio/x-raw;format=S16LE;rate=16000;channels=1, and returns its id.
func (u *Sessions) ExecuteOpen(format audio.Format) string {
	return u.writer.Open(format)
}

// ExecuteWrite adds the chunk to the session. A session that is not open is audio.ErrNoSession.
func (u *Sessions) ExecuteWrite(id string, chunk []byte) error {
	return u.writer.Write(id, chunk)
}

// ExecuteRead sends the chunks of the session to send from the first one, and returns nil once the session is closed
// and every chunk is sent. It returns audio.ErrNoSession for a session the core does not hold, audio.ErrNotRouted for
// a session routed to another plugin or to none, also once the core routes it away during the read, the error of send
// and the error of the context.
func (u *Sessions) ExecuteRead(ctx context.Context, pluginID, id string, send func(audio.Chunk) error) error {
	return u.reader.Read(ctx, pluginID, id, send)
}

// ExecuteClose ends the sound of the session: its reader gets the chunks still held, then the end. A session that is
// not open is already closed.
func (u *Sessions) ExecuteClose(id string) {
	u.writer.Close(id)
}

// ExecuteDiscard closes the session and releases its sound.
func (u *Sessions) ExecuteDiscard(id string) {
	u.writer.Drop(id)
}

// ExecuteCloseAll ends every audio session, as when the application leaves the screen: each reader gets the chunks
// still held, then the end, which ends the call that reads it.
func (u *Sessions) ExecuteCloseAll() {
	u.writer.CloseAll()
}
