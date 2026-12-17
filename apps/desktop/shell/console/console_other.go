//go:build !windows

package console

// AttachParent does nothing here: a program started from a terminal writes to it.
func AttachParent() {}
