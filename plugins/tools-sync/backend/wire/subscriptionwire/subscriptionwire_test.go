package subscriptionwire_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	usecase "github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/subscriptionwire"
)

type identity struct {
	ports.Identity
	err error
}

func (i identity) GetPublicIdentity(context.Context) (sessiondomain.Identity, error) {
	return sessiondomain.Identity{}, i.err
}

type subscriptions struct {
	state subscription.State
	err   error
	calls int
}

func (s *subscriptions) GetSubscription(context.Context) (subscription.State, error) {
	s.calls++
	return s.state, s.err
}

func newMethods(id identity, source *subscriptions) *subscriptionwire.Subscription {
	return subscriptionwire.New(id, usecase.NewReadSubscription(usecase.Deps{Subscriptions: source}))
}

func TestGetSubscription_AnswersNoSubscriptionAndAsksNoServerWithoutAnIdentity(t *testing.T) {
	source := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive}}

	got, err := newMethods(identity{err: sessiondomain.ErrNoIdentity}, source).GetSubscription(t.Context(), api.GetSubscriptionRequest{})

	if err != nil || got.HasIdentity || source.calls != 0 {
		t.Errorf("GetSubscription = %+v, %v after %d calls; want no identity and no call", got, err, source.calls)
	}
}

func TestGetSubscription_ReturnsOtherFailuresAsErrors(t *testing.T) {
	failed := errors.New("the server is away")

	if _, err := newMethods(identity{}, &subscriptions{err: failed}).GetSubscription(t.Context(), api.GetSubscriptionRequest{}); !errors.Is(err, failed) {
		t.Errorf("GetSubscription = %v, want the failure", err)
	}
}

func TestGetSubscription_AnswersTheRoleAndTheActionsOfTheServer(t *testing.T) {
	source := &subscriptions{state: subscription.State{
		Phase: subscription.PhaseActive, Role: subscription.RoleOwner,
		Actions: []subscription.Action{subscription.ActionChangePlan, subscription.ActionOpenBillingPortal, subscription.ActionUnlink},
	}}

	got, err := newMethods(identity{}, source).GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if got.Role != api.RoleOwner || !slices.Equal(got.Actions, []api.Action{api.ActionChangePlan, api.ActionOpenBillingPortal, api.ActionUnlink}) {
		t.Errorf("role %q and actions %v, want owner with changePlan, openBillingPortal and unlink", got.Role, got.Actions)
	}
}

func TestGetSubscription_AnswersAMemberRoleAndNoRoleWhenTheServerSentNone(t *testing.T) {
	member := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, Role: subscription.RoleMember, Actions: []subscription.Action{subscription.ActionUnlink}}}
	legacy := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive}}

	gotMember, err := newMethods(identity{}, member).GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	gotLegacy, err := newMethods(identity{}, legacy).GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if gotMember.Role != api.RoleMember || !slices.Equal(gotMember.Actions, []api.Action{api.ActionUnlink}) {
		t.Errorf("member: role %q and actions %v, want member with unlink", gotMember.Role, gotMember.Actions)
	}
	if gotLegacy.Role != "" || len(gotLegacy.Actions) != 0 {
		t.Errorf("legacy: role %q and actions %v, want none", gotLegacy.Role, gotLegacy.Actions)
	}
}

func TestGetSubscription_ReturnsTheCancellation(t *testing.T) {
	canceled := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, IsCanceled: true}}
	renewing := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive}}

	gotCanceled, err := newMethods(identity{}, canceled).GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	gotRenewing, err := newMethods(identity{}, renewing).GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if !gotCanceled.IsCanceled || gotRenewing.IsCanceled {
		t.Errorf("canceled %v and renewing %v, want true and false", gotCanceled.IsCanceled, gotRenewing.IsCanceled)
	}
}
