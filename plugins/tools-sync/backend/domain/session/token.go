package session

import (
	"errors"
	"fmt"
)

// ErrAccountDropped means the account was dropped while a sign-in ran: the session it got belongs to an identity this
// device no longer holds.
var ErrAccountDropped = errors.New("the account was dropped during the sign-in")

// TokenState is the token of the session this device keeps, with the deletions of the cloud data and the drops of the
// account since the last sign-in that succeeded. A sign-in copies the state before it starts and keeps its token only
// when no deletion and no drop came since.
type TokenState struct {
	token     string
	deletions uint64
	drops     uint64
}

// GetToken returns the token of the session, empty before the first sign-in and after a deletion or a drop.
func (s *TokenState) GetToken() string { return s.token }

// IsDeleted reports whether the cloud data of the account was deleted since the last sign-in that succeeded.
func (s *TokenState) IsDeleted() bool { return s.deletions > 0 }

// SetDeleted records a deletion of the cloud data and drops the token of the session the server ended.
func (s *TokenState) SetDeleted() {
	s.token = ""
	s.deletions++
}

// DropAccount drops the token, for an identity that is gone or belongs to another account.
func (s *TokenState) DropAccount() {
	s.token = ""
	s.drops++
}

// SetToken keeps the token of a sign-in that began from the state initial. It returns ErrUnauthenticated
// when the cloud data was deleted since, and ErrAccountDropped when the account was dropped since.
func (s *TokenState) SetToken(initial TokenState, token string) error {
	if s.deletions != initial.deletions {
		return fmt.Errorf("the cloud data was deleted during the sign-in: %w", ErrUnauthenticated)
	}
	if s.drops != initial.drops {
		return ErrAccountDropped
	}
	s.deletions, s.token = 0, token
	return nil
}
