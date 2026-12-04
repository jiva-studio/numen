package windowsession

// IsWindowClosed reports whether the window has flushed for its close. It does not wait for a flush
// that runs.
type IsWindowClosed struct {
	guard *Guard
}

// NewIsWindowClosed makes the use case over the guard of the window.
func NewIsWindowClosed(guard *Guard) IsWindowClosed {
	return IsWindowClosed{guard: guard}
}

// Execute returns true once a close flush has written every page.
func (u IsWindowClosed) Execute() bool {
	return u.guard.isClosed()
}
