// Package permission is the permission of the person to send content of this device to the AI companies behind the
// Compute server.
package permission

import "errors"

// State is what the person decided.
type State string

const (
	// Undecided is the state before the first decision. It permits nothing.
	Undecided State = "undecided"
	// Allowed permits every request.
	Allowed State = "allowed"
	// Off is a refused or a withdrawn permission.
	Off State = "off"
)

var (
	// ErrNotAllowed means a request with content was stopped, as the person has not allowed it.
	ErrNotAllowed = errors.New("the person has not allowed sending data to AI companies")
	// ErrNotADecision means the state is not one a person can choose.
	ErrNotADecision = errors.New("the state is neither allowed nor off")
)
