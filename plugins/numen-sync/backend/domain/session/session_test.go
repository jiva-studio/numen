package session_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
)

func TestASessionNeverPrintsItsToken(t *testing.T) {
	s := session.Session{Token: "secret-bearer-token", ExpiresAt: time.Unix(1_795_000_000, 0), AccountFingerprint: "3F2A 91C0"}

	for name, text := range map[string]string{
		"%v": fmt.Sprintf("%v", s), "%+v": fmt.Sprintf("%+v", s), "%s": fmt.Sprint(s), "pointer": fmt.Sprintf("%v", &s),
	} {
		if strings.Contains(text, "secret-bearer-token") {
			t.Errorf("%s prints the token: %q", name, text)
		}
		if text != "[session]" {
			t.Errorf("%s = %q, want [session]", name, text)
		}
	}
}

func TestDeviceRevokedError_NamesTheRevokedDeviceAndNotTheServerAnswer(t *testing.T) {
	err := fmt.Errorf("sign in: %w", session.DeviceRevokedError{Chain: []byte("chain"), Cause: errors.New("permission denied")})

	if got := err.Error(); got != "sign in: this device was revoked" {
		t.Errorf("Error() = %q, want %q", got, "sign in: this device was revoked")
	}
}

func TestIsTerminal_CoversEveryTerminalError(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"device revoked", session.DeviceRevokedError{}, true},
		{"update required", session.ErrUpdateRequired, true},
		{"no identity", session.ErrNoIdentity, true},
		{"sync not chosen", session.ErrSyncNotChosen, true},
		{"unauthenticated", session.ErrUnauthenticated, true},
		{"account deleted", session.ErrAccountDeleted, true},
		{"transient", errors.New("temporary"), false},
		{"nil", nil, false},
	} {
		if got := session.IsTerminal(tc.err); got != tc.want {
			t.Errorf("IsTerminal(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
