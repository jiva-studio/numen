package subscriptionwire_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
	usecase "github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/subscriptionwire"
)

type identity struct {
	ports.Identity
	err error
}

func (i identity) GetPublicIdentity(context.Context) (sessiondomain.Identity, error) {
	return sessiondomain.Identity{}, i.err
}

type subscriptions struct {
	ports.Subscriptions
	state subscription.State
	err   error
	asked []string
}

func (s *subscriptions) UnlinkSubscription(_ context.Context, requestID string) (subscription.State, error) {
	s.asked = append(s.asked, "unlink "+requestID)
	return s.state, s.err
}

func (s *subscriptions) ResumeSubscription(_ context.Context, requestID string) (subscription.State, error) {
	s.asked = append(s.asked, "resume "+requestID)
	return s.state, s.err
}

func (s *subscriptions) ChangePlan(_ context.Context, plan, requestID string) (subscription.State, error) {
	s.asked = append(s.asked, plan+" "+requestID)
	return s.state, s.err
}

func (s *subscriptions) GetSubscription(context.Context) (subscription.State, error) {
	return s.state, s.err
}

func (s *subscriptions) LinkSubscription(_ context.Context, key string) (subscription.State, error) {
	s.asked = append(s.asked, key)
	return s.state, s.err
}

func newPayments(id identity, source *subscriptions) *subscriptionwire.Payments {
	return subscriptionwire.NewPayments(id, nil, nil, usecase.NewResumeSubscription(source))
}

func newMethods(id identity, source *subscriptions) *subscriptionwire.Subscription {
	deps := usecase.Deps{Subscriptions: source}
	return subscriptionwire.New(id, subscriptionwire.UseCases{
		Read: usecase.NewReadSubscription(deps), List: usecase.NewListPlans(deps), Change: usecase.NewChangePlan(deps),
		Link: usecase.NewLinkSubscription(deps), Unlink: usecase.NewUnlinkSubscription(deps),
	})
}

func TestLinkSubscription_ReturnsTheSubscriptionAfterTheLink(t *testing.T) {
	source := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, PlanID: "plus", QuotaBytes: 100}}

	got, err := newMethods(identity{}, source).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "abcde-fghij"})
	if err != nil {
		t.Fatal(err)
	}

	if got.Refusal != "" || got.Subscription.Phase != api.PhaseActive || got.Subscription.Plan != "plus" || !got.Subscription.HasIdentity {
		t.Errorf("response = %+v, want an active subscription on the plan plus and no refusal", got)
	}
	if len(source.asked) != 1 || source.asked[0] != "abcde-fghij" {
		t.Errorf("keys asked = %v, want the key as typed", source.asked)
	}
}

func TestLinkSubscription_AnswersARefusedKeyWithItsReason(t *testing.T) {
	for name, one := range map[string]struct {
		err  error
		want api.LinkRefusal
	}{
		"unknown key":        {err: subscription.ErrNoSuchKey, want: api.LinkRefusalNoSuchKey},
		"used key":           {err: subscription.ErrKeyUsed, want: api.LinkRefusalKeyUsed},
		"account subscribed": {err: subscription.ErrAlreadySubscribed, want: api.LinkRefusalAlreadySubscribed},
		"payment reversed":   {err: subscription.ErrPaymentReversed, want: api.LinkRefusalPaymentReversed},
		"no billing":         {err: subscription.ErrBillingUnavailable, want: api.LinkRefusalBillingUnavailable},
	} {
		got, err := newMethods(identity{}, &subscriptions{err: one.err}).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "key"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if got.Refusal != one.want {
			t.Errorf("%s: refusal = %q, want %q", name, got.Refusal, one.want)
		}
	}
}

func TestLinkSubscription_AnswersTheWaitInWholeSecondsForTooManyAttempts(t *testing.T) {
	source := &subscriptions{err: subscription.KeyRateLimitedError{RetryAfter: 1500 * time.Millisecond}}

	got, err := newMethods(identity{}, source).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "key"})
	if err != nil {
		t.Fatal(err)
	}

	if got.Refusal != api.LinkRefusalTooManyAttempts || got.RetryAfterSeconds != 2 {
		t.Errorf("response = %+v, want too many attempts and 2 seconds", got)
	}
}

func TestLinkSubscription_ReturnsOtherFailuresAsErrors(t *testing.T) {
	want := errors.New("the server is down")

	_, err := newMethods(identity{}, &subscriptions{err: want}).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "key"})

	if !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}

func TestLinkSubscription_AsksNoServerWhenThisDeviceHasNoIdentity(t *testing.T) {
	source := &subscriptions{}

	_, err := newMethods(identity{err: sessiondomain.ErrNoIdentity}, source).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "key"})

	if !errors.Is(err, sessiondomain.ErrNoIdentity) || len(source.asked) != 0 {
		t.Errorf("error = %v and %d keys asked, want ErrNoIdentity and none", err, len(source.asked))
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

func TestUnlinkSubscription_ReturnsTheSubscriptionAfterTheRelease(t *testing.T) {
	source := &subscriptions{state: subscription.State{Phase: subscription.PhaseNone}}

	got, err := newMethods(identity{}, source).UnlinkSubscription(t.Context(), api.UnlinkSubscriptionRequest{RequestID: "leave-the-family"})
	if err != nil {
		t.Fatal(err)
	}

	if got.Subscription.Phase != api.PhaseNone || !got.Subscription.HasIdentity || got.Subscription.Role != "" || !slices.Equal(source.asked, []string{"unlink leave-the-family"}) {
		t.Errorf("response = %+v after %d calls, want the subscription of the account with no role after one call", got, len(source.asked))
	}
}

func TestUnlinkSubscription_ReturnsServerErrorsAndAsksNoServerWithoutIdentity(t *testing.T) {
	want := errors.New("the server is down")
	source := &subscriptions{}

	_, errServer := newMethods(identity{}, &subscriptions{err: want}).UnlinkSubscription(t.Context(), api.UnlinkSubscriptionRequest{RequestID: "leave-the-family"})
	_, errIdentity := newMethods(identity{err: sessiondomain.ErrNoIdentity}, source).UnlinkSubscription(t.Context(), api.UnlinkSubscriptionRequest{RequestID: "leave-the-family"})

	if !errors.Is(errServer, want) {
		t.Errorf("error = %v, want %v", errServer, want)
	}
	if !errors.Is(errIdentity, sessiondomain.ErrNoIdentity) || len(source.asked) != 0 {
		t.Errorf("error = %v and %d calls, want ErrNoIdentity and none", errIdentity, len(source.asked))
	}
}

func TestChangePlanAndUnlinkSubscription_SendTheRequestIDOfTheAction(t *testing.T) {
	source := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, PlanID: "pro"}}
	methods := newMethods(identity{}, source)

	if _, err := methods.ChangePlan(t.Context(), api.ChangePlanRequest{Plan: "pro", RequestID: "change-to-pro"}); err != nil {
		t.Fatal(err)
	}
	if _, err := methods.UnlinkSubscription(t.Context(), api.UnlinkSubscriptionRequest{RequestID: "leave-the-family"}); err != nil {
		t.Fatal(err)
	}

	if want := []string{"pro change-to-pro", "unlink leave-the-family"}; !slices.Equal(source.asked, want) {
		t.Errorf("asked = %v, want %v", source.asked, want)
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

func TestResumeSubscription_SendsTheRequestIDAndReturnsTheSubscriptionThatRenews(t *testing.T) {
	source := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, PlanID: "plus", Actions: []subscription.Action{subscription.ActionResume}}}

	got, err := newPayments(identity{}, source).ResumeSubscription(t.Context(), api.ResumeSubscriptionRequest{RequestID: "renew-plus"})
	if err != nil {
		t.Fatal(err)
	}

	if got.Subscription.IsCanceled || !slices.Equal(got.Subscription.Actions, []api.Action{api.ActionResume}) || !slices.Equal(source.asked, []string{"resume renew-plus"}) {
		t.Errorf("response = %+v after %v, want the renewing subscription after one resume", got, source.asked)
	}
}

func TestResumeSubscription_AsksNoServerWithoutIdentity(t *testing.T) {
	source := &subscriptions{}

	_, err := newPayments(identity{err: sessiondomain.ErrNoIdentity}, source).ResumeSubscription(t.Context(), api.ResumeSubscriptionRequest{RequestID: "renew-plus"})

	if !errors.Is(err, sessiondomain.ErrNoIdentity) || len(source.asked) != 0 {
		t.Errorf("error = %v and %d calls, want ErrNoIdentity and none", err, len(source.asked))
	}
}

func TestGetSubscription_AnswersEmptyWithoutAskingTheServerWhenThisDeviceHasNoIdentity(t *testing.T) {
	source := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, QuotaBytes: 100, UsedBytes: 10}}

	got, err := newMethods(identity{err: sessiondomain.ErrNoIdentity}, source).GetSubscription(t.Context(), api.GetSubscriptionRequest{})

	if err != nil || !reflect.DeepEqual(got, api.GetSubscriptionResponse{}) {
		t.Errorf("GetSubscription = %+v, %v; want an empty answer", got, err)
	}
}

func TestGetSubscription_ReturnsTheFailureOfTheIdentityAndOfTheServer(t *testing.T) {
	locked := errors.New("the keychain is locked")
	down := errors.New("the server is down")
	for name, one := range map[string]struct {
		identity identity
		source   *subscriptions
		want     error
	}{
		"an identity that cannot be read": {identity: identity{err: locked}, source: &subscriptions{}, want: locked},
		"a server that fails":             {identity: identity{}, source: &subscriptions{err: down}, want: down},
	} {
		got, err := newMethods(one.identity, one.source).GetSubscription(t.Context(), api.GetSubscriptionRequest{})

		if !errors.Is(err, one.want) || got.HasIdentity {
			t.Errorf("%s: GetSubscription = %+v, %v; want %v and an empty answer", name, got, err, one.want)
		}
	}
}

func TestGetSubscription_AnswersTheTimesInUTCAndNoneTheServerDidNotSend(t *testing.T) {
	berlin := time.FixedZone("CET", 3600)
	source := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, PeriodEnd: time.Date(2026, time.December, 31, 1, 0, 0, 0, berlin)}}

	got, err := newMethods(identity{}, source).GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if got.PeriodEndAt != "2026-12-31T00:00:00Z" || got.WritesEndAt != "" || got.DeleteAt != "" {
		t.Errorf("times %q, %q, %q; want the end of the period in UTC and no other", got.PeriodEndAt, got.WritesEndAt, got.DeleteAt)
	}
}

func TestChangePlan_ReturnsTheSubscriptionAfterTheChange(t *testing.T) {
	source := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, PlanID: "pro", QuotaBytes: 200}}

	got, err := newMethods(identity{}, source).ChangePlan(t.Context(), api.ChangePlanRequest{Plan: "pro", RequestID: "change-to-pro"})

	if err != nil || got.Subscription.Plan != "pro" || got.Subscription.QuotaBytes != 200 || !got.Subscription.HasIdentity {
		t.Errorf("ChangePlan = %+v, %v; want the subscription on the plan pro", got, err)
	}
}

func TestChangePlan_ReturnsAFailureWithAnEmptySubscription(t *testing.T) {
	down := errors.New("the server is down")
	for name, one := range map[string]struct {
		identity identity
		source   *subscriptions
		want     error
	}{
		"no identity":         {identity: identity{err: sessiondomain.ErrNoIdentity}, source: &subscriptions{}, want: sessiondomain.ErrNoIdentity},
		"a server that fails": {identity: identity{}, source: &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, PlanID: "plus"}, err: down}, want: down},
	} {
		got, err := newMethods(one.identity, one.source).ChangePlan(t.Context(), api.ChangePlanRequest{Plan: "pro", RequestID: "change-to-pro"})

		if !errors.Is(err, one.want) || !reflect.DeepEqual(got, api.ChangePlanResponse{}) {
			t.Errorf("%s: ChangePlan = %+v, %v; want %v and an empty answer", name, got, err, one.want)
		}
	}
	noIdentity := &subscriptions{}
	change := api.ChangePlanRequest{Plan: "pro", RequestID: "change-to-pro"}
	if _, err := newMethods(identity{err: sessiondomain.ErrNoIdentity}, noIdentity).ChangePlan(t.Context(), change); err == nil || len(noIdentity.asked) != 0 {
		t.Errorf("ChangePlan without identity = %v after %d calls, want an error and no call", err, len(noIdentity.asked))
	}
}

func TestLinkSubscription_AnswersNoWaitButForTooManyAttempts(t *testing.T) {
	for name, one := range map[string]struct {
		identity identity
		source   *subscriptions
	}{
		"a linked key":     {identity: identity{}, source: &subscriptions{state: subscription.State{Phase: subscription.PhaseActive}}},
		"an unknown key":   {identity: identity{}, source: &subscriptions{err: subscription.ErrNoSuchKey}},
		"a server failure": {identity: identity{}, source: &subscriptions{err: errors.New("the server is down")}},
		"no identity":      {identity: identity{err: sessiondomain.ErrNoIdentity}, source: &subscriptions{}},
	} {
		got, err := newMethods(one.identity, one.source).LinkSubscription(t.Context(), api.LinkSubscriptionRequest{LicenseKey: "key"})

		if got.RetryAfterSeconds != 0 {
			t.Errorf("%s: wait %d seconds with %v, want none", name, got.RetryAfterSeconds, err)
		}
	}
}

func TestResumeSubscription_ReturnsTheFailureOfTheServer(t *testing.T) {
	down := errors.New("the server is down")

	payments := newPayments(identity{}, &subscriptions{state: subscription.State{Phase: subscription.PhaseActive}, err: down})
	got, err := payments.ResumeSubscription(t.Context(), api.ResumeSubscriptionRequest{RequestID: "renew-plus"})

	if !errors.Is(err, down) || got.Subscription.HasIdentity {
		t.Errorf("ResumeSubscription = %+v, %v; want the failure and an empty answer", got, err)
	}
}

func TestGetSubscription_AnswersTheStoreOfTheSubscription(t *testing.T) {
	for store, want := range map[subscription.Store]api.Store{
		subscription.StoreNone:       "",
		subscription.StoreWebsite:    api.StoreWebsite,
		subscription.StoreGooglePlay: api.StoreGooglePlay,
		subscription.StoreAppStore:   api.StoreAppStore,
		subscription.StoreOther:      api.StoreOther,
	} {
		source := &subscriptions{state: subscription.State{Phase: subscription.PhaseActive, Store: store}}

		got, err := newMethods(identity{}, source).GetSubscription(t.Context(), api.GetSubscriptionRequest{})
		if err != nil {
			t.Fatal(err)
		}

		if got.Store != want {
			t.Errorf("store %v is answered as %q, want %q", store, got.Store, want)
		}
	}
}

func TestGetSubscription_AnswersWhetherAPaymentFailed(t *testing.T) {
	for _, want := range []bool{true, false} {
		source := &subscriptions{state: subscription.State{Phase: subscription.PhaseReadOnly, IsPaymentFailed: want}}

		got, err := newMethods(identity{}, source).GetSubscription(t.Context(), api.GetSubscriptionRequest{})
		if err != nil {
			t.Fatal(err)
		}

		if got.IsPaymentFailed != want {
			t.Errorf("failed payment = %v, want %v", got.IsPaymentFailed, want)
		}
	}
}
