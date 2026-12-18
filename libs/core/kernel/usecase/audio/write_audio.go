package audio

// SessionWriter adds the chunks of a session.
type SessionWriter interface {
	// Write adds the chunk after the chunks written before it, or fails with audio.ErrNoSession.
	Write(id string, chunk []byte) error
}

// WriteAudio adds the sound a window records to its session.
type WriteAudio struct {
	sessions SessionWriter
}

// NewWriteAudio returns the use case over the sessions.
func NewWriteAudio(sessions SessionWriter) *WriteAudio {
	return &WriteAudio{sessions: sessions}
}

// Execute adds the chunk to the session. A session that is not open is audio.ErrNoSession.
func (u *WriteAudio) Execute(id string, chunk []byte) error {
	return u.sessions.Write(id, chunk)
}
