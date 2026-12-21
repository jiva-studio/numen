package session

import "errors"

// ErrAccountDropped means the account was dropped while a sign-in ran: the session it got belongs to an identity this
// device no longer holds.
var ErrAccountDropped = errors.New("the account was dropped during the sign-in")

// TokenState is the token of the session this device keeps, with the drops of the account since the last sign-in that
// succeeded. A sign-in copies the state before it starts and keeps its token only when no drop came since.
type TokenState struct {
	token string
	drops uint64
}

// GetToken returns the token of the session, empty before the first sign-in and after a drop.
func (s *TokenState) GetToken() string { return s.token }

// DropAccount drops the token, for an identity that is gone or belongs to another account.
func (s *TokenState) DropAccount() {
	s.token = ""
	s.drops++
}

// SetToken keeps the token of a sign-in that began from the state initial. It returns ErrAccountDropped when the account
// was dropped since.
func (s *TokenState) SetToken(initial TokenState, token string) error {
	if s.drops != initial.drops {
		return ErrAccountDropped
	}
	s.token = token
	return nil
}
