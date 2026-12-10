package shareinvite

import (
	"context"
	"encoding/hex"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/relay"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
)

var errRelayAway = errors.New("the relay did not answer")

type approvedOffer struct {
	env         *unitEnv
	offer       *offer
	fingerprint string
	person      *identity.LinkChannel
}

func newApprovedOffer(t *testing.T, failures int32) approvedOffer {
	t.Helper()
	owner, reader := newUnitPerson(t), newUnitPerson(t)
	channelID := [idSize]byte{31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46}
	key := hex.EncodeToString(channelID[:])
	env := newUnitEnv(owner)
	hs := buildUnitHandshake(t, channelID, env.deps.Server)
	var left atomic.Int32
	left.Store(failures)
	env.relay.sendFn = func(context.Context, []byte, relay.Side, []byte) (uint32, error) {
		if left.Add(-1) >= 0 {
			return 0, errRelayAway
		}
		return 1, nil
	}
	o := &offer{
		id: channelID[:], vault: "v1", folder: "Recipes", name: "Kitchen", expiresAt: env.clock.now.Add(time.Hour), channel: hs.displayerCh,
		request: &domainshare.LinkRequest{Chain: reader.chain, Name: "Anna Laptop", Fingerprint: reader.fingerprint},
	}
	env.hub.offers[key] = o
	return approvedOffer{env: env, offer: o, fingerprint: reader.fingerprint, person: hs.scannerCh}
}

func TestApprove_ConfirmingAgainAfterAFailedDeliverySendsTheSameInvitation(t *testing.T) {
	t.Parallel()
	a := newApprovedOffer(t, 1)
	env, o, fingerprint := a.env, a.offer, a.fingerprint
	key := hex.EncodeToString(o.id)
	if err := NewApprove(env.deps, env.hub).Execute(t.Context(), key, fingerprint); !errors.Is(err, errRelayAway) {
		t.Fatalf("first Approve = %v, want the failure of the relay", err)
	}

	if err := NewApprove(env.deps, env.hub).Execute(t.Context(), key, fingerprint); err != nil {
		t.Fatalf("Approve again = %v, want the invitation sent", err)
	}

	if len(env.sharing.calls) != 1 {
		t.Errorf("the reader was added %d times, want once", len(env.sharing.calls))
	}
	if !o.isDone {
		t.Error("the request is not done after the invitation was sent")
	}
}

func TestApprove_SendsTheInvitationAgainAfterAFailedDelivery(t *testing.T) {
	t.Parallel()
	a := newApprovedOffer(t, 2)
	env, o, fingerprint := a.env, a.offer, a.fingerprint
	if err := NewApprove(env.deps, env.hub).Execute(t.Context(), hex.EncodeToString(o.id), fingerprint); !errors.Is(err, errRelayAway) {
		t.Fatalf("Approve = %v, want the failure of the relay", err)
	}

	for len(env.hub.tasks) > 0 {
		(<-env.hub.tasks)(t.Context())
	}

	if sends := len(env.relay.sendCalls); sends != 3 || !o.isDone {
		t.Errorf("sends = %d, done = %v; want the invitation sent on the third try", sends, o.isDone)
	}
}

func TestApprove_RetriedInvitation_OpensForThePerson(t *testing.T) {
	t.Parallel()
	a := newApprovedOffer(t, 2)
	env, o, fingerprint, person := a.env, a.offer, a.fingerprint, a.person
	if err := NewApprove(env.deps, env.hub).Execute(t.Context(), hex.EncodeToString(o.id), fingerprint); !errors.Is(err, errRelayAway) {
		t.Fatalf("Approve = %v, want the failure of the relay", err)
	}

	for len(env.hub.tasks) > 0 {
		(<-env.hub.tasks)(t.Context())
	}

	delivered := env.relay.sendCalls[len(env.relay.sendCalls)-1].body
	plain, err := person.Open(delivered)
	if err != nil {
		t.Fatalf("the person opens the delivered invitation with %v, want it opened", err)
	}
	if message, err := syncformat.New().DecodeLinkMessage(plain); err != nil || message.Invitation == "" {
		t.Errorf("delivered message = (%+v, %v), want the invitation", message, err)
	}
}

func TestDecline_RefusedWhileTheApprovalIsSent(t *testing.T) {
	t.Parallel()
	a := newApprovedOffer(t, 1)
	env, o, fingerprint := a.env, a.offer, a.fingerprint
	key := hex.EncodeToString(o.id)
	if err := NewApprove(env.deps, env.hub).Execute(t.Context(), key, fingerprint); !errors.Is(err, errRelayAway) {
		t.Fatalf("Approve = %v, want the failure of the relay", err)
	}

	if err := NewDecline(env.deps, env.hub).Execute(t.Context(), key); !errors.Is(err, domainshare.ErrApprovalSending) {
		t.Fatalf("Decline = %v, want %v", err, domainshare.ErrApprovalSending)
	}
	for len(env.hub.tasks) > 0 {
		(<-env.hub.tasks)(t.Context())
	}

	if sends := len(env.relay.sendCalls); sends != 2 || !o.isDone {
		t.Errorf("sends = %d, done = %v; want the invitation sent on the second try and no decline sent", sends, o.isDone)
	}
}
