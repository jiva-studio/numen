package session_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
)

func TestDeviceRevokedError_NamesTheRevocationAndUnwrapsToTheServerError(t *testing.T) {
	t.Parallel()
	serverErr := errors.New("permission_denied: rejected")
	err := error(session.DeviceRevokedError{Chain: []byte("chain-without-this-device"), Cause: serverErr})

	if err.Error() != "this device was revoked" || !errors.Is(err, serverErr) {
		t.Errorf("DeviceRevokedError = %q, unwraps to the server error %v; want the message and the server error", err, errors.Is(err, serverErr))
	}
}

func TestRateLimitedError_NamesTheWaitAndMatchesErrRateLimited(t *testing.T) {
	t.Parallel()
	serverErr := errors.New("resource_exhausted: rejected")
	err := error(session.RateLimitedError{RetryAfter: 30 * time.Second, Cause: serverErr})

	if !strings.Contains(err.Error(), "30s") || !errors.Is(err, session.ErrRateLimited) || !errors.Is(err, serverErr) {
		t.Errorf("RateLimitedError = %q, want the wait named, ErrRateLimited and the server error", err)
	}
}

func TestSession_IsLiveOnlyWithATokenBeforeItsEnd(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, time.December, 19, 12, 0, 0, 0, time.UTC)
	for name, one := range map[string]struct {
		session session.Session
		isLive  bool
	}{
		"a session that lasts":    {session: session.Session{Token: "session-1", ExpiresAt: noon.Add(time.Hour)}, isLive: true},
		"a session without token": {session: session.Session{Token: "", ExpiresAt: noon.Add(time.Hour)}, isLive: false},
		"a session that ends":     {session: session.Session{Token: "session-1", ExpiresAt: noon.Add(time.Minute)}, isLive: false},
	} {
		if got := one.session.IsLive(noon, time.Minute); got != one.isLive {
			t.Errorf("%s: IsLive = %v, want %v", name, got, one.isLive)
		}
	}
}

func TestChainStaleError_ReturnsTheMessageOfTheServerAndUnwrapsToIt(t *testing.T) {
	t.Parallel()
	answer := errors.New("failed_precondition: the chain moved on")
	err := error(session.ChainStaleError{Head: []byte("head"), Cause: answer})

	if err.Error() != answer.Error() || !errors.Is(err, answer) {
		t.Errorf("ChainStaleError = %q, want the message of the server and the server error", err)
	}
}
