package audio

import "github.com/jiva-studio/numen/libs/core/kernel/domain/audio"

// SessionOpener starts a session with an id no other session has.
type SessionOpener interface {
	// Open opens a session whose chunks have the media type and returns its id.
	Open(format audio.Format) string
}

// OpenAudio opens an audio session for a window to write.
type OpenAudio struct {
	sessions SessionOpener
}

// NewOpenAudio returns the use case over the sessions.
func NewOpenAudio(sessions SessionOpener) *OpenAudio {
	return &OpenAudio{sessions: sessions}
}

// Execute opens a session whose chunks have the media type, such as audio/x-raw;format=S16LE;rate=16000;channels=1, and returns
// its id.
func (u *OpenAudio) Execute(format audio.Format) string {
	return u.sessions.Open(format)
}
