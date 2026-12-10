package session_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

func TestTokenState_KeepsNoTokenOfASignInThatBeganBeforeTheAccountWasDropped(t *testing.T) {
	t.Parallel()
	var state session.TokenState
	initial := state

	state.DropAccount()

	if err := state.SetToken(initial, "token-1"); !errors.Is(err, session.ErrAccountDropped) || state.GetToken() != "" {
		t.Errorf("SetToken = %v and token %q, want ErrAccountDropped and no token", err, state.GetToken())
	}
	if err := state.SetToken(state, "token-2"); err != nil || state.GetToken() != "token-2" {
		t.Errorf("SetToken = %v and token %q after the drop, want the token of the sign-in that began after it", err, state.GetToken())
	}
}

func TestTokenState_KeepsNoTokenOfASignInThatBeganBeforeTheCloudDataWasDeleted(t *testing.T) {
	t.Parallel()
	var state session.TokenState
	initial := state

	state.SetDeleted()

	if err := state.SetToken(initial, "token-1"); !errors.Is(err, session.ErrUnauthenticated) || state.GetToken() != "" || !state.IsDeleted() {
		t.Errorf("SetToken = %v, token %q, deleted %t; want ErrUnauthenticated, no token and the deletion kept", err, state.GetToken(), state.IsDeleted())
	}
	if err := state.SetToken(state, "token-2"); err != nil || state.IsDeleted() {
		t.Errorf("SetToken = %v and deleted %t after the deletion, want the token kept and the deletion cleared", err, state.IsDeleted())
	}
}
