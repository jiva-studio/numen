package cloud_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
)

var errNoSignIn = errors.New("this device may not sign in")

// newRefusingSignIn returns a config over a server that counts its requests, with no session and a sign-in that fails.
func newRefusingSignIn(t *testing.T) (cloud.Config, *atomic.Int64, *atomic.Int64) {
	t.Helper()
	var requests, signIns atomic.Int64
	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
	}))
	t.Cleanup(served.Close)
	return cloud.Config{
		Address: served.URL, HTTP: served.Client(), Stream: served.Client(),
		Token:   func() string { return "" },
		Refresh: func(context.Context, string) error { signIns.Add(1); return errNoSignIn },
	}, &requests, &signIns
}

func TestCloud_SignsInBeforeTheFirstCallAndSendsNothingWhenTheSignInFails(t *testing.T) {
	t.Parallel()
	for name, send := range map[string]func(ctx context.Context, cfg cloud.Config) error{
		"the chain of the account": func(ctx context.Context, cfg cloud.Config) error {
			_, err := cloud.NewAccountAPI(cfg).GetAccountChain(ctx)
			return err
		},
		"the subscription": func(ctx context.Context, cfg cloud.Config) error {
			_, err := cloud.NewSubscriptionAPI(cfg).GetSubscription(ctx)
			return err
		},
		"the plans": func(ctx context.Context, cfg cloud.Config) error {
			_, err := cloud.NewSubscriptionAPI(cfg).ListPlans(ctx)
			return err
		},
		"the stream of change hints": func(ctx context.Context, cfg cloud.Config) error {
			_, err := cloud.NewWatchAPI(cfg).Watch(ctx)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg, requests, signIns := newRefusingSignIn(t)

			err := send(t.Context(), cfg)

			if !errors.Is(err, errNoSignIn) {
				t.Errorf("error = %v, want the error of the sign-in", err)
			}
			if got := requests.Load(); got != 0 {
				t.Errorf("the server got %d requests without a session, want none", got)
			}
			if got := signIns.Load(); got != 1 {
				t.Errorf("signed in %d times, want once", got)
			}
		})
	}
}
