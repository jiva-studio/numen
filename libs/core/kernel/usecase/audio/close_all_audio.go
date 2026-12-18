package audio

// SessionsCloser ends the reads of every session and forgets the sessions.
type SessionsCloser interface {
	CloseAll()
}

// CloseAllAudio ends every audio session, as when the application leaves the screen: each reader gets the chunks
// still held, then the end, which ends the call that reads it.
type CloseAllAudio struct {
	sessions SessionsCloser
}

// NewCloseAllAudio returns the use case over the sessions.
func NewCloseAllAudio(sessions SessionsCloser) *CloseAllAudio {
	return &CloseAllAudio{sessions: sessions}
}

// Execute closes every open session.
func (u *CloseAllAudio) Execute() {
	u.sessions.CloseAll()
}
