package subscriptionwire_test

import (
	"context"
	"errors"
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

func TestGetSubscription_AnswersThePhaseOfTheServer(t *testing.T) {
	source := &subscriptions{state: subscription.State{Phase: subscription.PhaseGrace}}

	got, err := newMethods(identity{}, source).GetSubscription(t.Context(), api.GetSubscriptionRequest{})

	want := api.GetSubscriptionResponse{HasIdentity: true, IsSyncChosen: true, Phase: api.PhaseGrace}
	if err != nil || got != want {
		t.Errorf("GetSubscription = %+v, %v; want %+v", got, err, want)
	}
}

func TestGetSubscription_AnswersNoPhaseWhenSyncIsNotChosen(t *testing.T) {
	source := &subscriptions{err: sessiondomain.ErrSyncNotChosen}

	got, err := newMethods(identity{}, source).GetSubscription(t.Context(), api.GetSubscriptionRequest{})

	want := api.GetSubscriptionResponse{HasIdentity: true, IsSyncChosen: false, Phase: ""}
	if err != nil || got != want {
		t.Errorf("GetSubscription = %+v, %v; want %+v", got, err, want)
	}
}
