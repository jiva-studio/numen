package session_test

import (
	"errors"
	"testing"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

func TestAServerEndsTheSessionOfARevokedDeviceAndRefusesItsSignIn(t *testing.T) {
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	laptop := stacktest.NewDevice(t)
	phone := laptop.AddDevice(t)
	first, second := stacktest.NewSession(server, clock, laptop), stacktest.NewSession(server, clock, phone)
	for _, c := range []*stacktest.Session{first, second} {
		if err := c.SignIn(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := first.AppendChain(t.Context(), laptop.RevokeDevice(t, phone).Bytes()); err != nil {
		t.Fatal(err)
	}

	if second.HasSession(t) {
		t.Error("the revoked device still has a session")
	}
	err := second.SignIn(t.Context())

	if revoked, isRevoked := errors.AsType[domain.DeviceRevokedError](err); !isRevoked || len(revoked.Chain) == 0 {
		t.Errorf("sign-in error = %v, want the refusal that carries the chain", err)
	}
}
