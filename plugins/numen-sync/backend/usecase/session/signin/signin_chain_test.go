package signin_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
)

var errChainRefused = errors.New("the chain does not extend the chain of this device")

// joiningIdentity holds the chain of a restore until its account is joined, which happens after joinAfter waits of its clock.
type joiningIdentity struct {
	identity
	waits     int
	joinAfter int
}

func (i *joiningIdentity) GetPublicIdentity(ctx context.Context) (domain.Identity, error) {
	public, err := i.identity.GetPublicIdentity(ctx)
	public.Chain = []byte("restored")
	if i.waits >= i.joinAfter {
		public.Chain = []byte("joined")
	}
	return public, err
}

func (*joiningIdentity) Now() time.Time { return getNow() }

func (i *joiningIdentity) Wait(ctx context.Context, _ time.Duration) error {
	i.waits++
	return ctx.Err()
}

type chainServer struct{ server }

func (s *chainServer) SignIn(ctx context.Context, proof domain.Proof) (domain.Session, error) {
	current, err := s.server.SignIn(ctx, proof)
	if !bytes.Equal(proof.Chain, []byte("joined")) {
		return domain.Session{}, domain.ChainStaleError{Head: []byte("account"), Cause: nil}
	}
	return current, err
}

type refusingChains struct{}

func (refusingChains) AdoptChain(context.Context, []byte) error { return errChainRefused }

func TestSignIn_WaitsForARestoredIdentityToJoinTheChainOfItsAccount(t *testing.T) {
	t.Parallel()
	device, asked := &joiningIdentity{joinAfter: 3}, &chainServer{}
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
	device, asked := &joiningIdentity{joinAfter: 1000}, &chainServer{}
	use := signin.NewSignIn(signin.Deps{Identity: device, Server: asked, Clock: device, Chains: refusingChains{}, Choice: nil})

	_, err := use.Execute(t.Context())

	if !errors.Is(err, errChainRefused) {
		t.Errorf("Execute = %v, want the refusal of the chain", err)
	}
	if device.waits != 40 || asked.signIns != 1 {
		t.Errorf("waits = %d and sign-ins = %d, want 40 waits and no second sign-in", device.waits, asked.signIns)
	}
}
