package cloud

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// accountServer answers the reads of the account with fixed messages, rejects the writes and counts the calls of each
// procedure.
type accountServer struct {
	t     *testing.T
	mu    sync.Mutex
	calls map[string]int
}

func (s *accountServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.calls[r.URL.Path]++
	s.mu.Unlock()
	answers := map[string]func() ([]byte, error){
		accountv1connect.AccountServiceGetAccountChainProcedure: func() ([]byte, error) {
			return wiretest.EncodeMessage(&accountv1.GetAccountChainResponse{Chain: []byte("chain")})
		},
		syncv1connect.CatalogServiceGetCatalogProcedure: func() ([]byte, error) {
			return wiretest.EncodeMessage(&syncv1.GetCatalogResponse{Entries: []*syncv1.CatalogEntry{{Version: 1}}})
		},
		accountv1connect.SubscriptionServiceGetSubscriptionProcedure: func() ([]byte, error) {
			return wiretest.EncodeMessage(&accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "prod_basic"})
		},
		syncv1connect.ShareServiceListSharesProcedure: func() ([]byte, error) {
			return wiretest.EncodeMessage(&syncv1.ListSharesResponse{Shares: []*syncv1.ShareSummary{{ShareRootId: []byte("share")}}})
		},
	}
	encode, isRead := answers[r.URL.Path]
	if !isRead {
		writeConnectError(s.t, w, http.StatusBadRequest, "invalid_argument", "rejected")
		return
	}
	raw, err := encode()
	writeProtoBytes(s.t, w, raw, err)
}

func (s *accountServer) countCalls(procedure string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[procedure]
}

// accountAPIs is every API of the account over one stub server.
type accountAPIs struct {
	server       *accountServer
	account      *AccountAPI
	catalog      *CatalogAPI
	subscription *SubscriptionAPI
	shares       *ShareAPI
	revisions    *RevisionAPI
}

func newAccountAPIs(t *testing.T) accountAPIs {
	t.Helper()
	server := &accountServer{t: t, mu: sync.Mutex{}, calls: map[string]int{}}
	served := httptest.NewServer(server)
	t.Cleanup(served.Close)
	cfg := Config{Address: served.URL, SignInAddress: served.URL, HTTP: served.Client(), Token: func() string { return "session-token" }}
	return accountAPIs{
		server: server, account: NewAccountAPI(cfg), catalog: NewCatalogAPI(cfg), subscription: NewSubscriptionAPI(cfg),
		shares: NewShareAPI(cfg), revisions: NewRevisionAPI(cfg),
	}
}

func (a accountAPIs) readAll(t *testing.T) {
	t.Helper()
	if _, err := a.account.GetAccountChain(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.catalog.GetCatalog(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := a.subscription.GetSubscription(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.shares.ListShares(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshot_ServesTheReadsOfEveryAPIFromOneServerRead(t *testing.T) {
	t.Parallel()
	apis := newAccountAPIs(t)
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	snapshot.Serve(apis.account, apis.catalog, apis.subscription, apis.shares, apis.revisions)
	snapshot.OpenStream()

	for range 3 {
		apis.readAll(t)
	}

	for _, procedure := range []string{
		accountv1connect.AccountServiceGetAccountChainProcedure, syncv1connect.CatalogServiceGetCatalogProcedure,
		accountv1connect.SubscriptionServiceGetSubscriptionProcedure, syncv1connect.ShareServiceListSharesProcedure,
	} {
		if got := apis.server.countCalls(procedure); got != 1 {
			t.Errorf("server reads of %s = %d, want 1 for three reads", procedure, got)
		}
	}
}

func TestSnapshot_ReadsTheSubscriptionAgainAfterACommitOrAPlanChange(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		write func(t *testing.T, apis accountAPIs)
	}{
		{name: "a commit", write: func(t *testing.T, apis accountAPIs) {
			t.Helper()
			if _, err := apis.revisions.CommitRevisions(t.Context(), []byte("vault"), []*syncv1.Revision{{}}); err == nil {
				t.Error("CommitRevisions the server rejects succeeded, want an error")
			}
		}},
		{name: "a plan change", write: func(t *testing.T, apis accountAPIs) {
			t.Helper()
			if _, err := apis.subscription.ChangePlan(t.Context(), "prod_pro", "change-to-pro"); err == nil {
				t.Error("ChangePlan the server rejects succeeded, want an error")
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			apis := newAccountAPIs(t)
			snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
			snapshot.Serve(apis.subscription, apis.revisions)
			snapshot.OpenStream()

			if _, err := apis.subscription.GetSubscription(t.Context()); err != nil {
				t.Fatal(err)
			}
			tc.write(t, apis)
			if _, err := apis.subscription.GetSubscription(t.Context()); err != nil {
				t.Fatal(err)
			}

			if got := apis.server.countCalls(accountv1connect.SubscriptionServiceGetSubscriptionProcedure); got != 2 {
				t.Errorf("server reads of the subscription = %d, want 2: one before and one after %s", got, tc.name)
			}
		})
	}
}

func TestSubscriptionHints_PassesAHintOfTheChainToTheSnapshot(t *testing.T) {
	t.Parallel()
	apis := newAccountAPIs(t)
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	snapshot.Serve(apis.account)
	hints := NewSubscriptionHints(snapshot)
	hints.OpenStream()
	if _, err := apis.account.GetAccountChain(t.Context()); err != nil {
		t.Fatal(err)
	}

	hints.ApplyAccount(ports.AccountHint{ChainLength: 2})
	if _, err := apis.account.GetAccountChain(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := apis.server.countCalls(accountv1connect.AccountServiceGetAccountChainProcedure); got != 2 {
		t.Errorf("server reads of the chain = %d, want 2: the hint of a longer chain drops the stored one", got)
	}
}
