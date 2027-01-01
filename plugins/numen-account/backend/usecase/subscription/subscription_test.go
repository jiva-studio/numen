package subscription_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	domain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
)

// accountServer returns the same answer to every call and records the calls with their arguments.
type accountServer struct {
	state   domain.State
	plans   []domain.Plan
	address string
	err     error
	calls   []string
}

func (s *accountServer) GetSubscription(context.Context) (domain.State, error) {
	s.calls = append(s.calls, "GetSubscription")
	return s.state, s.err
}

func (s *accountServer) ListPlans(context.Context, bool) ([]domain.Plan, error) {
	s.calls = append(s.calls, "ListPlans")
	return s.plans, s.err
}

func (s *accountServer) ChangePlan(_ context.Context, plan, requestID string) (domain.State, error) {
	s.calls = append(s.calls, "ChangePlan "+plan+" "+requestID)
	return s.state, s.err
}

func (s *accountServer) LinkSubscription(_ context.Context, licenseKey string) (domain.State, error) {
	s.calls = append(s.calls, "LinkSubscription "+licenseKey)
	return s.state, s.err
}

func (s *accountServer) UnlinkSubscription(_ context.Context, requestID string) (domain.State, error) {
	s.calls = append(s.calls, "UnlinkSubscription "+requestID)
	return s.state, s.err
}

func (s *accountServer) ResumeSubscription(_ context.Context, requestID string) (domain.State, error) {
	s.calls = append(s.calls, "ResumeSubscription "+requestID)
	return s.state, s.err
}

func (s *accountServer) CreateCheckout(_ context.Context, plan, requestID string) (string, error) {
	s.calls = append(s.calls, "CreateCheckout "+plan+" "+requestID)
	return s.address, s.err
}

func (s *accountServer) CreatePortalSession(context.Context) (string, error) {
	s.calls = append(s.calls, "CreatePortalSession")
	return s.address, s.err
}

func TestEveryUseCaseReturnsTheAnswerOfTheServer(t *testing.T) {
	state := domain.State{Phase: domain.PhaseActive, PlanID: "plus"}
	plans := []domain.Plan{{ID: "plus"}}
	const address = "https://pay.example/checkout/abc"
	for call, one := range map[string]struct {
		execute func(ctx context.Context, server *accountServer) (any, error)
		want    any
	}{
		"GetSubscription": {want: state, execute: func(ctx context.Context, server *accountServer) (any, error) {
			return subscription.NewReadSubscription(subscription.Deps{Subscriptions: server}).Execute(ctx)
		}},
		"ListPlans": {want: plans, execute: func(ctx context.Context, server *accountServer) (any, error) {
			return subscription.NewListPlans(subscription.Deps{Subscriptions: server}).Execute(ctx)
		}},
		"ChangePlan plus request-1": {want: state, execute: func(ctx context.Context, server *accountServer) (any, error) {
			return subscription.NewChangePlan(subscription.Deps{Subscriptions: server}).Execute(ctx, "plus", "request-1")
		}},
		"LinkSubscription abcde-fghij": {want: state, execute: func(ctx context.Context, server *accountServer) (any, error) {
			return subscription.NewLinkSubscription(subscription.Deps{Subscriptions: server}).Execute(ctx, "abcde-fghij")
		}},
		"UnlinkSubscription request-1": {want: state, execute: func(ctx context.Context, server *accountServer) (any, error) {
			return subscription.NewUnlinkSubscription(subscription.Deps{Subscriptions: server}).Execute(ctx, "request-1")
		}},
		"ResumeSubscription request-1": {want: state, execute: func(ctx context.Context, server *accountServer) (any, error) {
			return subscription.NewResumeSubscription(server).Execute(ctx, "request-1")
		}},
		"CreateCheckout plus request-1": {want: address, execute: func(ctx context.Context, server *accountServer) (any, error) {
			return subscription.NewCreateCheckout(server, nil).Execute(ctx, "plus", "request-1")
		}},
		"CreatePortalSession": {want: address, execute: func(ctx context.Context, server *accountServer) (any, error) {
			return subscription.NewCreatePortalSession(server).Execute(ctx)
		}},
	} {
		t.Run(call, func(t *testing.T) {
			server := &accountServer{state: state, plans: plans, address: address}

			got, err := one.execute(t.Context(), server)
			server.err = domain.ErrBillingUnavailable
			_, serverErr := one.execute(t.Context(), server)

			if err != nil || !reflect.DeepEqual(got, one.want) {
				t.Errorf("Execute() = (%+v, %v), want %+v", got, err, one.want)
			}
			if !errors.Is(serverErr, domain.ErrBillingUnavailable) {
				t.Errorf("error = %v, want ErrBillingUnavailable of the server", serverErr)
			}
			if !slices.Equal(server.calls, []string{call, call}) {
				t.Errorf("calls = %q, want %q twice", server.calls, call)
			}
		})
	}
}
