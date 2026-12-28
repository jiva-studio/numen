package session_test

import (
	"errors"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/chaintest"
	"testing"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

// devicePair is an account of two computers on a server.
type devicePair struct {
	server *stacktest.Server
	first  *synctest.Computer
	second *synctest.Computer
}

func newDevicePair(t *testing.T) *devicePair {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	first := synctest.NewFirstComputer(t, server, clock, "Test", words)
	second := synctest.NewSecondComputer(t, server, clock, "Copy", words, first)
	return &devicePair{server: server, first: first, second: second}
}

func newRevokedPair(t *testing.T) *devicePair {
	t.Helper()
	p := newDevicePair(t)
	p.revokeSecond(t)
	return p
}

func (p *devicePair) revokeSecond(t *testing.T) {
	t.Helper()
	if err := p.first.Fake.RevokeDevice(p.second.Fake.Public().DeviceSignKey); err != nil {
		t.Fatal(err)
	}
	if published, err := chaintest.PublishChain(t.Context(), p.first); err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the revoke published", published, err)
	}
}

func TestAServerEndsTheSessionOfARevokedDeviceAndRefusesItsSignIn(t *testing.T) {
	p := newRevokedPair(t)

	if p.second.HasSession(t) {
		t.Error("the revoked device still has a session")
	}
	err := p.second.SignIn(t.Context())

	if revoked, isRevoked := errors.AsType[domain.DeviceRevokedError](err); !isRevoked || len(revoked.Chain) == 0 {
		t.Errorf("sign-in error = %v, want the refusal that carries the chain", err)
	}
}
