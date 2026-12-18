package audio

// SessionCloser ends the writes of a session while its unread sound stays readable.
type SessionCloser interface {
	// Close closes the session; one that is not open is already closed.
	Close(id string)
	// Drop releases the session and its sound.
	Drop(id string)
}

// CloseAudio ends the sound of a session: its reader gets the chunks still held, then the end.
type CloseAudio struct {
	sessions SessionCloser
}

// NewCloseAudio returns the use case over the sessions.
func NewCloseAudio(sessions SessionCloser) *CloseAudio {
	return &CloseAudio{sessions: sessions}
}

// Execute closes the session. A session that is not open is already closed.
func (u *CloseAudio) Execute(id string) {
	u.sessions.Close(id)
}

// Discard closes the session and releases its sound.
func (u *CloseAudio) Discard(id string) {
	u.sessions.Drop(id)
}
