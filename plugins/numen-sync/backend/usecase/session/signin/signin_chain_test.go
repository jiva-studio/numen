package signin_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
)

var errChainRefused = errors.New("the core refuses the chain")

func readChain(device *stacktest.Device) []byte {
	_, chain := device.GetIdentity()
	return chain.Bytes()
}

// joiningIdentity holds the chain of a restore until its account is joined, which happens after joinAfter waits of its clock.
type joiningIdentity struct {
	identity
	restored, joined []byte
	waits            int
	joinAfter        int
}

func (i *joiningIdentity) GetPublicIdentity(ctx context.Context) (domain.Identity, error) {
	public, err := i.identity.GetPublicIdentity(ctx)
	public.Chain = i.restored
	if i.waits >= i.joinAfter {
		public.Chain = i.joined
	}
	return public, err
}

func (*joiningIdentity) Now() time.Time { return getNow() }

func (i *joiningIdentity) Wait(ctx context.Context, _ time.Duration) error {
	i.waits++
	return ctx.Err()
}

// chainServer holds the chain head and opens a session only for the joined chain.
type chainServer struct {
	server
	head, joined []byte
}

func (s *chainServer) SignIn(ctx context.Context, proof domain.Proof) (domain.Session, error) {
	current, err := s.server.SignIn(ctx, proof)
	if !bytes.Equal(proof.Chain, s.joined) {
		return domain.Session{}, domain.ChainStaleError{Head: s.head, Cause: nil}
	}
	return current, err
}

type refusingChains struct{}

func (refusingChains) AdoptChain(context.Context, []byte) error { return errChainRefused }

// newUnjoinedRestore returns a device whose restore wrote a chain of its own, and the server that holds the chain of the account.
func newUnjoinedRestore(t *testing.T, joinAfter int) (*joiningIdentity, *chainServer) {
	t.Helper()
	first := stacktest.NewDevice(t)
	head := readChain(first)
	joined := readChain(first.AddDevice(t))
	return &joiningIdentity{restored: readChain(stacktest.NewDevice(t)), joined: joined, joinAfter: joinAfter}, &chainServer{head: head, joined: joined}
}

func TestSignIn_WaitsForARestoredIdentityToJoinTheChainOfItsAccount(t *testing.T) {
	t.Parallel()
	device, asked := newUnjoinedRestore(t, 3)
	use := signin.NewSignIn(signin.Deps{Identity: device, Server: asked, Clock: device, Chains: refusingChains{}, Choice: nil})

	current, err := use.Execute(t.Context())

	if err != nil || current.Token != "token" {
		t.Fatalf("Execute = (%+v, %v), want the session of the joined identity", current, err)
	}
	if asked.signIns != 2 {
		t.Errorf("the server was asked for %d sign-ins, want one before the join and one after it", asked.signIns)
	}
}

func TestSignIn_ReturnsWhyTheChainWasRefusedWhenTheIdentityJoinsNoAccount(t *testing.T) {
	t.Parallel()
	device, asked := newUnjoinedRestore(t, 1000)
	use := signin.NewSignIn(signin.Deps{Identity: device, Server: asked, Clock: device, Chains: refusingChains{}, Choice: nil})

	_, err := use.Execute(t.Context())

	if !errors.Is(err, errChainRefused) {
		t.Errorf("Execute = %v, want the refusal of the chain", err)
	}
	if device.waits != 40 || asked.signIns != 1 {
		t.Errorf("waits = %d and sign-ins = %d, want 40 waits and no second sign-in", device.waits, asked.signIns)
	}
}

func TestSignIn_ReturnsAtOnceWhereNoJoinCanChangeTheRefusedChain(t *testing.T) {
	t.Parallel()
	first := stacktest.NewDevice(t)
	behind := readChain(first)
	removed := first.AddDevice(t)
	revoked := first.RevokeDevice(t, removed).Bytes()
	voided := readChain(first.AddDevice(t))

	for name, one := range map[string]struct{ presented, head []byte }{
		"the chain of the account moved on and the core cannot store it": {presented: behind, head: revoked},
		"another entry took the place of the one that added this device": {presented: voided, head: revoked},
		"the chain of this device cannot be read":                        {presented: []byte("noise"), head: revoked},
		"the chain of the server cannot be read":                         {presented: behind, head: []byte("noise")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			device := &joiningIdentity{restored: one.presented, joinAfter: 1000}
			asked := &chainServer{head: one.head, joined: []byte("none")}
			use := signin.NewSignIn(signin.Deps{Identity: device, Server: asked, Clock: device, Chains: refusingChains{}, Choice: nil})

			_, err := use.Execute(t.Context())

			if !errors.Is(err, errChainRefused) || device.waits != 0 || asked.signIns != 1 {
				t.Errorf("Execute = %v after %d waits and %d sign-ins, want the refusal at once", err, device.waits, asked.signIns)
			}
		})
	}
}
