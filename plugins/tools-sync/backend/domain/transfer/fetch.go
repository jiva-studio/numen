package transfer

import "errors"

var (
	// ErrNotAbsent means the vault does not list the file as absent.
	ErrNotAbsent = errors.New("the file is not listed as absent")
	// ErrNoRecord means the vault lists the file as absent and the sync has no record of it.
	ErrNoRecord = errors.New("the sync has no record of the file")
	// ErrHeadChanged means the head of the file on the server is not the one the vault lists.
	ErrHeadChanged = errors.New("the head of the file is not the one listed")
)
