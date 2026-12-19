package cloud_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
)

// standIn records the path and the bearer of each request and answers each with the Connect error of the next code of
// its list, the last one again once they run out.
type standIn struct {
	mu      sync.Mutex
	paths   []string
	bearers []string
	codes   []string
	URL     string
}

// getStatus returns the HTTP status Connect sends with each code the stand-ins answer.
func getStatus(code string) int {
	switch code {
	case codeUnauthenticated:
		return http.StatusUnauthorized
	case codePermissionDenied:
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}

const (
	codeInternal         = "internal"
	codeUnauthenticated  = "unauthenticated"
	codePermissionDenied = "permission_denied"
)

func newStandIn(t *testing.T, codes ...string) *standIn {
	t.Helper()
	s := &standIn{codes: codes}
	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		code := s.codes[min(len(s.paths), len(s.codes)-1)]
		s.paths = append(s.paths, r.URL.Path)
		s.bearers = append(s.bearers, r.Header.Get("Authorization"))
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(getStatus(code))
		if _, err := w.Write([]byte(`{"code":"` + code + `","message":"refused by the stand-in"}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(served.Close)
	s.URL = served.URL
	return s
}

func (s *standIn) getPaths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.paths)
}

func (s *standIn) getBearers() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.bearers)
}

func getNoon() time.Time { return time.Date(2026, time.December, 19, 12, 0, 0, 0, time.UTC) }

func TestCloud_ReadsTheChainAndTheSubscriptionAtTheSignInAddressAndTheCatalogAtTheSyncAddress(t *testing.T) {
	t.Parallel()
	syncServer, signInServer := newStandIn(t, codeInternal), newStandIn(t, codeInternal)
	cfg := cloud.Config{
		Address: syncServer.URL, SignInAddress: signInServer.URL, HTTP: &http.Client{}, Stream: &http.Client{},
		Token: func() string { return "token-of-the-account-server" }, Refresh: func(context.Context, string) error { return nil },
	}

	_, chainErr := cloud.NewAccountAPI(cfg).GetAccountChain(t.Context())
	_, subscriptionErr := cloud.NewSubscriptionAPI(cfg).GetSubscription(t.Context())
	_, catalogErr := cloud.NewCatalogAPI(cfg).GetCatalog(t.Context(), 0)
	_, deleteErr := cloud.NewCatalogAPI(cfg).DeleteVault(t.Context(), make([]byte, 16), make([]byte, 16), make([]byte, 64))

	if chainErr == nil || subscriptionErr == nil || catalogErr == nil || deleteErr == nil {
		t.Fatalf("errors = %v, %v, %v, %v, want the refusals of the stand-ins", chainErr, subscriptionErr, catalogErr, deleteErr)
	}
	if got := signInServer.getPaths(); !slices.Equal(got, []string{"/numen.account.v1.AccountService/GetAccountChain", "/numen.account.v1.SubscriptionService/GetSubscription"}) {
		t.Errorf("the sign-in server got %v, want the chain and the subscription", got)
	}
	if got := syncServer.getPaths(); !slices.Equal(got, []string{"/numen.sync.v1.CatalogService/GetCatalog", "/numen.sync.v1.CatalogService/DeleteVault"}) {
		t.Errorf("the sync server got %v, want the catalog and the vault deletion", got)
	}
	for _, bearer := range append(signInServer.getBearers(), syncServer.getBearers()...) {
		if bearer != "Bearer token-of-the-account-server" {
			t.Errorf("a request carried %q, want the token of the account server", bearer)
		}
	}
}

func TestCloud_SignsInAgainAtTheSignInAddressAndRepeatsAnUnauthenticatedCallAtTheSyncAddress(t *testing.T) {
	t.Parallel()
	syncServer := newStandIn(t, codeUnauthenticated, codeInternal)
	signIn := signintest.NewServer(t, getNoon, func(_, _, _ []byte) bool { return true }, "second-token")
	var mu sync.Mutex
	token := "first-token"
	cfg := cloud.Config{
		Address: syncServer.URL, SignInAddress: signIn.URL, HTTP: &http.Client{}, Stream: &http.Client{},
		Token: func() string {
			mu.Lock()
			defer mu.Unlock()
			return token
		},
		Refresh: func(ctx context.Context, _ string) error {
			client := accountclient.NewSignInClient(signIn.URL, &http.Client{}, getNoon)
			challenge, err := client.GetChallenge(ctx, make([]byte, 32))
			if err != nil {
				return err
			}
			opened, err := client.SignIn(ctx, accountclient.Proof{ChallengeID: challenge.ID, DeviceSignKey: make([]byte, 32), Signature: make([]byte, 64), Chain: nil})
			if err != nil {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			token = opened.Token
			return nil
		},
	}

	_, err := cloud.NewCatalogAPI(cfg).GetCatalog(t.Context(), 0)

	if errors.Is(err, session.ErrUnauthenticated) {
		t.Errorf("error = %v, want the call repeated after the new sign-in", err)
	}
	if got := signIn.CountSignIns(); got != 1 {
		t.Errorf("the sign-in server opened %d sessions, want 1", got)
	}
	if got := syncServer.getBearers(); !slices.Equal(got, []string{"Bearer first-token", "Bearer second-token"}) {
		t.Errorf("the sync server got the bearers %v, want the old token and then the token of the new sign-in", got)
	}
}

func TestCloud_TakesAPermissionDeniedOfTheSignInServerAsAnErrorAndDoesNotSignInAgain(t *testing.T) {
	t.Parallel()
	signInServer := newStandIn(t, codePermissionDenied)
	var refreshes int
	cfg := cloud.Config{
		Address: signInServer.URL, SignInAddress: signInServer.URL, HTTP: &http.Client{}, Stream: &http.Client{},
		Token: func() string { return "token-of-numen-sync" }, Refresh: func(context.Context, string) error { refreshes++; return nil },
	}

	_, chainErr := cloud.NewAccountAPI(cfg).GetAccountChain(t.Context())
	_, subscriptionErr := cloud.NewSubscriptionAPI(cfg).GetSubscription(t.Context())

	for name, err := range map[string]error{"chain": chainErr, "subscription": subscriptionErr} {
		if err == nil || errors.Is(err, session.ErrUnauthenticated) {
			t.Errorf("%s: error = %v, want the refusal, not an ended session", name, err)
		}
	}
	if refreshes != 0 || len(signInServer.getPaths()) != 2 {
		t.Errorf("signed in %d times and sent %d calls, want no sign-in and one call each", refreshes, len(signInServer.getPaths()))
	}
}
