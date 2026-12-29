package windowsession

import (
	"context"
	"errors"
	"time"
)

// ShutdownBound is how long a resource of the window may take to close.
const ShutdownBound = time.Second

// CloseWindow shuts the door on every question, stops the passes behind the vault, waits for them,
// and closes what the window holds open.
type CloseWindow struct {
	door    Door
	closers []CloseFunc
	leaving []CloseFunc
	session vaultSession
}

// NewCloseWindow makes the use case over the door, the session of the window and the resources it
// closes, in the order they depend on each other in.
func NewCloseWindow(door Door, session *Session, closers ...CloseFunc) CloseWindow {
	return CloseWindow{door: door, closers: closers, leaving: nil, session: session}
}

// WithLeaving returns the use case with what is due when the application is left.
func (u CloseWindow) WithLeaving(leaving ...CloseFunc) CloseWindow {
	u.leaving = leaving
	return u
}

// Leave does what is due when the application is left, before the plugins do their last work. The window stays open.
func (u CloseWindow) Leave(ctx context.Context) error {
	var failures []error
	for _, leave := range u.leaving {
		failures = append(failures, leave(ctx))
	}
	return errors.Join(failures...)
}

// Execute closes the window. The resources close in the order they are given, which is the order they
// depend on each other in.
func (u CloseWindow) Execute(ctx context.Context) error {
	// Searches, note reads and link lookups read the index directly; the index
	// closes after the last of them has finished.
	u.door.Close()
	u.session.stopVault()

	var failures []error
	for _, closer := range u.closers {
		failures = append(failures, closeResource(context.WithoutCancel(ctx), closer))
	}
	return errors.Join(failures...)
}

func closeResource(ctx context.Context, closer CloseFunc) error {
	bound, stop := context.WithTimeout(ctx, ShutdownBound)
	defer stop()
	return closer(bound)
}
