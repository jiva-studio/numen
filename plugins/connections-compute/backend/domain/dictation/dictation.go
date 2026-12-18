// Package dictation is the speech of an audio session of the core recognized while it is written.
package dictation

import "errors"

// ErrNoAudio means the core gave no sound for the session: it holds no such session, or it refused it to this
// plugin.
var ErrNoAudio = errors.New("the core gives no sound for the audio session")

// ErrUnsupportedFormat means the media type of the sound is one the server is not told how to read.
var ErrUnsupportedFormat = errors.New("the server is not told how to read sound of this media type")

// ErrEndedEarly means the server ended the recognition before the session was read to its end.
var ErrEndedEarly = errors.New("the server ended the recognition before the end of the sound")

// Request is one dictation: the audio session of the core to read, and the language of the speech as a BCP-47
// tag, empty to leave it to the server.
type Request struct {
	SourceID string
	Language string
}

// Chunk is a piece of the sound of the session and its media type.
type Chunk struct {
	Data   []byte
	Format string
}

// Stream is how the sound is sent to the server: its media type and the language of the speech.
type Stream struct {
	Format   string
	Language string
}

// Transcript is the text of a stretch of speech. One that is not final is replaced by the next; a final one
// stays.
type Transcript struct {
	Text    string
	IsFinal bool
}
