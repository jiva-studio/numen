package session_test

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/chaintest"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/contact"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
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

func (p *devicePair) startKeep(t *testing.T) (*session.Keep, *signin.SignIn) {
	t.Helper()
	signIns := groups.Session{
		Identity: p.second.Account, Server: p.second.Sessions, Health: p.second.NewHealth(), Clock: p.second.Clock, Chains: p.second.Client,
		Jitter: stacktest.NewJitter(1), Report: func(context.Context, error) {},
	}
	keep, signIn, _ := signIns.NewChoosingKeep(contact.New(), chosenSync{})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- keep.Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("keep ended with %v, want the cancel of its context", err)
		}
	})
	return keep, signIn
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

func TestKeep_RevokedDeviceRaisesItemAndPassesServerChainToCore(t *testing.T) {
	p := newRevokedPair(t)
	p.startKeep(t)

	eventually(t, "the item that says the device was revoked", func() bool { return p.second.HasItemKey("device-revoked") })
	eventually(t, "the core marking the device revoked", func() bool { return p.second.Fake.Public().IsRevoked })
	if !hasError(p.second, "This device was revoked") {
		t.Error("no error says This device was revoked")
	}
	if p.first.Fake.Public().IsRevoked {
		t.Error("the device that revoked is revoked too")
	}
}

func TestKeep_RaisesTheRevokeACallFindsBeforeTheSessionIsDueForRenewal(t *testing.T) {
	p := newDevicePair(t)
	keep, signIn := p.startKeep(t)
	eventually(t, "a session of the keep", func() bool { return signIn.GetToken() != "" })
	p.revokeSecond(t)

	err := keep.Refresh(t.Context(), signIn.GetToken())

	if revoked, isRevoked := errors.AsType[domain.DeviceRevokedError](err); !isRevoked || len(revoked.Chain) == 0 {
		t.Fatalf("Refresh = %v, want the refusal of a revoked device", err)
	}
	eventually(t, "the item that says the device was revoked", func() bool { return p.second.HasItemKey("device-revoked") })
	eventually(t, "the core marking the device revoked", func() bool { return p.second.Fake.Public().IsRevoked })
}

func hasError(c *synctest.Computer, text string) bool {
	return slices.ContainsFunc(c.Health.List(), func(item health.Item) bool { return item.Text == text && item.Severity == health.Error })
}
