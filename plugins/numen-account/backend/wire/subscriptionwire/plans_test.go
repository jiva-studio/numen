package subscriptionwire_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/choice"
	usecase "github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/subscriptionwire"
)

// shelf is the plans the server sells.
type shelf struct {
	ports.Subscriptions
	plans    []subscription.Plan
	err      error
	asked    int
	isPublic bool
}

func (s *shelf) ListPlans(_ context.Context, isPublic bool) ([]subscription.Plan, error) {
	s.asked++
	s.isPublic = isPublic
	return s.plans, s.err
}

func newPlanMethods(id identity, plans *shelf) *subscriptionwire.Subscription {
	return subscriptionwire.New(id, subscriptionwire.UseCases{List: usecase.NewListPlans(usecase.Deps{Subscriptions: plans})})
}

func TestListPlans_AnswersThePlansOfTheServer(t *testing.T) {
	plans := &shelf{plans: []subscription.Plan{
		{ID: "basic", Name: "Basic", QuotaBytes: 10 << 30, PriceCents: 500, Currency: "USD", Period: subscription.PeriodMonth, IsRecommended: true, UsageMultiple: 5},
		{ID: "basic-year", Name: "Basic", QuotaBytes: 10 << 30, PriceCents: 5000, Currency: "USD", Period: subscription.PeriodYear},
	}}

	got, err := newPlanMethods(identity{}, plans).ListPlans(t.Context(), api.ListPlansRequest{})

	want := []api.Plan{
		{ID: "basic", Name: "Basic", QuotaBytes: 10 << 30, PriceCents: 500, Currency: "USD", Period: api.PeriodMonth, IsRecommended: true, UsageMultiple: 5},
		{ID: "basic-year", Name: "Basic", QuotaBytes: 10 << 30, PriceCents: 5000, Currency: "USD", Period: api.PeriodYear},
	}
	if err != nil || !reflect.DeepEqual(got.Plans, want) {
		t.Errorf("ListPlans = %+v, %v; want %+v", got.Plans, err, want)
	}
}

func TestListPlans_ReturnsTheFailureOfTheServerWithNoPlans(t *testing.T) {
	down := errors.New("the account server is down")
	plans := &shelf{plans: []subscription.Plan{{ID: "basic", Period: subscription.PeriodMonth, IsRecommended: true}}, err: down}

	got, err := newPlanMethods(identity{}, plans).ListPlans(t.Context(), api.ListPlansRequest{})

	if !errors.Is(err, down) || got.Plans != nil {
		t.Errorf("ListPlans = %+v, %v; want no plans and the failure of the server", got.Plans, err)
	}
}

func TestListPlans_ReadsThePublicCatalogWithoutAnIdentity(t *testing.T) {
	plans := &shelf{}
	id := identity{err: sessiondomain.ErrNoIdentity}
	choose := choice.NewChoose(choice.Deps{Identity: id})
	list := usecase.NewListPlans(usecase.Deps{Subscriptions: plans, Choose: choose})
	methods := subscriptionwire.New(id, subscriptionwire.UseCases{List: list})

	_, err := methods.ListPlans(t.Context(), api.ListPlansRequest{})

	if err != nil || plans.asked != 1 || !plans.isPublic {
		t.Errorf("ListPlans = %v after %d calls, public = %v, want one public read", err, plans.asked, plans.isPublic)
	}
}

func TestListPlans_AnswersTheProductsOfTheStores(t *testing.T) {
	plans := &shelf{plans: []subscription.Plan{
		{ID: "plus", Period: subscription.PeriodMonth, StoreProducts: []subscription.StoreProduct{
			{Store: subscription.StoreGooglePlay, ProductID: "plus", BasePlanID: "monthly"},
			{Store: subscription.StoreAppStore, ProductID: "plus.monthly"},
		}},
		{ID: "max", Period: subscription.PeriodMonth},
	}}

	got, err := newPlanMethods(identity{}, plans).ListPlans(t.Context(), api.ListPlansRequest{})

	want := []api.Plan{
		{ID: "plus", Period: api.PeriodMonth, StoreProducts: []api.StoreProduct{
			{Store: api.StoreGooglePlay, ProductID: "plus", BasePlanID: "monthly"},
			{Store: api.StoreAppStore, ProductID: "plus.monthly"},
		}},
		{ID: "max", Period: api.PeriodMonth},
	}
	if err != nil || !reflect.DeepEqual(got.Plans, want) {
		t.Errorf("ListPlans = %+v, %v; want %+v", got.Plans, err, want)
	}
}
