package windowsession

// CanQuit reports whether the window has flushed for its close, so the application may quit. It does
// not wait for a flush that runs.
type CanQuit struct {
	guard *Guard
}

// NewCanQuit makes the use case over the guard of the window.
func NewCanQuit(guard *Guard) CanQuit {
	return CanQuit{guard: guard}
}

// Execute returns true once a close flush has written every page.
func (u CanQuit) Execute() bool {
	return u.guard.isClosed()
}
