// Package audio is the audio session of the core: the sound a window writes while a call of a connection names the
// session, read by the plugin the core routed that call to. The bytes are opaque to the core.
package audio

import "errors"

var (
	// ErrNoSession means the core holds no open session under the id.
	ErrNoSession = errors.New("no audio session is open under the id")
	// ErrNotRouted means the session is not routed to the plugin that asks for it.
	ErrNotRouted = errors.New("the audio session is not routed to the plugin")
)

// Format is the media type of the sound of a session, such as audio/x-raw;format=S16LE;rate=16000;channels=1.
type Format string

// Chunk is a piece of the sound of a session and the media type of the session.
type Chunk struct {
	Data   []byte
	Format Format
}
