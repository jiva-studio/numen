package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/process/processtest"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	accountadapter "github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hostvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/vaultnames"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/settingswire"
)

// choiceReadInterval is how long the sign-in of a device that did not choose Numen Sync waits before it reads the choice
// again. The wait starts once the sign-in read the choice and asked the server nothing.
const choiceReadInterval = 5 * time.Second

// waitLimit is how long a test waits for something the runtime does at once.
const waitLimit = 10 * time.Second

// signInLimit is how long a test waits for a sign-in that an action of the person starts.
const signInLimit = 3 * time.Second

// countingServer is a sync server that answers every request with 503, counts the requests by path and signals each
// on asked. Each request comes on a connection of its own, numbered as the server accepted it. The server accepts the
// connections in the order they were opened, so a connection the test opens at a point tells the requests sent after
// the point from those the plugin sent before it and the server read after it.
type countingServer struct {
	URL      string
	mu       sync.Mutex
	paths    []string
	conns    []int64
	marked   int64
	accepted atomic.Int64
	asked    chan struct{}
}

type connNumberKey struct{}

// markPath is the path of the request on the connection by which the test numbers a point.
const markPath = "/mark"

func newCountingServer(t *testing.T) *countingServer {
	t.Helper()
	s := &countingServer{URL: "", mu: sync.Mutex{}, paths: nil, conns: nil, marked: 0, accepted: atomic.Int64{}, asked: make(chan struct{}, 64)}
	served := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, isNumbered := r.Context().Value(connNumberKey{}).(int64)
		if !isNumbered {
			t.Errorf("the request for %s came on a connection the server did not number", r.URL.Path)
		}
		if r.URL.Path == markPath {
			s.mu.Lock()
			s.marked = conn
			s.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.mu.Lock()
		s.paths = append(s.paths, r.URL.Path)
		s.conns = append(s.conns, conn)
		s.mu.Unlock()
		select {
		case s.asked <- struct{}{}:
		default:
		}
		http.Error(w, "the sync server of the test answers nothing", http.StatusServiceUnavailable)
	}))
	served.Config.ConnContext = func(ctx context.Context, _ net.Conn) context.Context {
		return context.WithValue(ctx, connNumberKey{}, s.accepted.Add(1))
	}
	served.Config.SetKeepAlivesEnabled(false)
	served.Start()
	t.Cleanup(served.Close)
	s.URL = served.URL
	return s
}

func (s *countingServer) getPaths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.paths)
}

func (s *countingServer) markNow(t *testing.T) int64 {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.URL+markPath, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.marked
}

func (s *countingServer) getPathsOnConnsAcceptedAfter(count int64) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var paths []string
	for i, conn := range s.conns {
		if conn > count {
			paths = append(paths, s.paths[i])
		}
	}
	return paths
}

func (s *countingServer) countPath(path string) int {
	count := 0
	for _, one := range s.getPaths() {
		if one == path {
			count++
		}
	}
	return count
}

func newEmptyHost(t *testing.T) hostcall.Endpoint {
	t.Helper()
	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/proto")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(served.Close)
	return hostcall.Endpoint{BaseURL: served.URL, Token: "token"}
}

// computer is one computer with an identity, a health host, an installation with no vault and a plugin data folder
// the host grants, as the host of the application gives them to the plugin.
type computer struct {
	identity *accounttest.Fake
	health   *healthtest.Host
	process  *processtest.Host
	clock    *countingClock
	parts    parts
}

func newComputer(t *testing.T) *computer {
	t.Helper()
	return newComputerOf(t, accounttest.NewFake(t, syncprotocol.SignInPluginID), newEmptyHost(t))
}

func newComputerOf(t *testing.T, fake *accounttest.Fake, hostEndpoint hostcall.Endpoint) *computer {
	t.Helper()
	t.Setenv(cache.EnvDataDir, t.TempDir())
	healthHost := healthtest.NewHost(t)
	processHost := processtest.NewHost(t)
	accountEndpoint, err := hostcall.ReadVars(fake.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	healthEndpoint, err := hostcall.ReadVars(healthHost.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	client := account.NewClient(accountEndpoint)
	vaults := hostvault.New(host.NewHost(hostEndpoint), host.NewStoreClient(hostEndpoint), vaultnames.New())
	waits := &countingClock{System: clock.System{}, mu: sync.Mutex{}, started: map[time.Duration]int{}, active: 0}
	return &computer{
		identity: fake, health: healthHost, process: processHost, clock: waits,
		parts: parts{
			identity: accountadapter.New(client), client: client, health: health.NewClient(healthEndpoint), clock: waits,
			vaults: vaults, state: hoststore.New(vaults), process: processHost.NewClient(t),
		},
	}
}

func (d *computer) start(t *testing.T, server *countingServer) (*runtime, *Backend) {
	t.Helper()
	return d.startWith(t, map[string]string{settingswire.SettingServer: server.URL})
}

func (d *computer) startWith(t *testing.T, settings map[string]string) (*runtime, *Backend) {
	t.Helper()
	r := newRuntime(d.parts)
	t.Cleanup(r.stop)
	r.configure(settings)
	backend, err := r.getBackend()
	if err != nil {
		t.Fatalf("the runtime did not start over %s: %v", settings[settingswire.SettingServer], err)
	}
	return r, backend
}

func expectNoRequest(t *testing.T, server *countingServer, when string) {
	t.Helper()
	if paths := server.getPaths(); len(paths) != 0 {
		t.Fatalf("%s the plugin sent %d requests to the sync server, want none: %v", when, len(paths), paths)
	}
}

func expectSignIn(t *testing.T, server *countingServer, after int, when string) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(signInLimit)
	for server.countPath(syncv1connect.SignInServiceGetChallengeProcedure) <= after {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatalf("%s the plugin did not sign in to the sync server within %v; requests: %v", when, signInLimit, server.getPaths())
		}
	}
}

// countingClock is the clock of the machine that counts the waits started on it, by length, and the waits that run.
type countingClock struct {
	clock.System
	mu      sync.Mutex
	started map[time.Duration]int
	active  int
}

func (c *countingClock) Wait(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.started[d]++
	c.active++
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.active--
		c.mu.Unlock()
	}()
	return c.System.Wait(ctx, d)
}

func (c *countingClock) countWaits(d time.Duration) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.started[d]
}

func (c *countingClock) countRunningWaits() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active
}

func waitUntil(t *testing.T, what string, isDone func() bool) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(waitLimit)
	for !isDone() {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatalf("%s did not happen within %v", what, waitLimit)
		}
	}
}

func (d *computer) awaitChoiceRead(t *testing.T, after int) {
	t.Helper()
	// The sign-in waits choiceReadInterval only after it read that Numen Sync is not chosen.
	waitUntil(t, "the read of the choice by the sign-in", func() bool { return d.clock.countWaits(choiceReadInterval) > after })
}

func readJSONFields(t *testing.T, value any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{}
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

func expectNotChosenAnswer(t *testing.T, method string, value any) {
	t.Helper()
	fields := readJSONFields(t, value)
	if fields["hasIdentity"] != true {
		t.Errorf("%s answered hasIdentity = %v, want true: %v", method, fields["hasIdentity"], fields)
	}
	if chosen, isThere := fields["isSyncChosen"]; !isThere || chosen != false {
		t.Errorf("%s answered isSyncChosen = %v (present: %v), want false: %v", method, chosen, isThere, fields)
	}
}

func TestRuntime_SendsNothingToTheSyncServerWhileNumenSyncIsNotChosen(t *testing.T) {
	server := newCountingServer(t)
	d := newComputer(t)
	_, backend := d.start(t, server)
	ctx := t.Context()

	logError(t, getError(backend.Vaults.GetStatus(ctx, api.GetStatusRequest{})))
	logError(t, getError(backend.Subscription.GetSubscription(ctx, api.GetSubscriptionRequest{})))
	logError(t, getError(backend.Account.GetAccountState(ctx, api.GetAccountStateRequest{})))
	logError(t, getError(backend.Vaults.ListVaults(ctx, api.ListVaultsRequest{})))
	d.awaitChoiceRead(t, 0)

	expectNoRequest(t, server, "with an identity and no choice")
}

func TestRuntime_AnswersThatNumenSyncIsNotChosenWithoutAskingTheServer(t *testing.T) {
	server := newCountingServer(t)
	_, backend := newComputer(t).start(t, server)
	ctx := t.Context()

	subscription, err := backend.Subscription.GetSubscription(ctx, api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatalf("GetSubscription = %v, want an answer that Numen Sync is not chosen", err)
	}
	status, err := backend.Vaults.GetStatus(ctx, api.GetStatusRequest{})
	if err != nil {
		t.Fatalf("GetStatus = %v, want an answer that Numen Sync is not chosen", err)
	}

	expectNotChosenAnswer(t, "GetSubscription", subscription)
	if subscription.Phase != "" {
		t.Errorf("GetSubscription answered the phase %q, want none", subscription.Phase)
	}
	expectNotChosenAnswer(t, "GetStatus", status)
	if status.IsReachable {
		t.Error("GetStatus answered that the server is reachable, want not: it was not asked")
	}
	if paths := server.getPaths(); len(paths) != 0 {
		t.Errorf("the answers sent %d requests to the sync server, want none: %v", len(paths), paths)
	}
}

func TestRuntime_RaisesNoHealthItemWhileNumenSyncIsNotChosen(t *testing.T) {
	server := newCountingServer(t)
	d := newComputer(t)
	d.start(t, server)

	d.awaitChoiceRead(t, 0)

	if items := d.health.List(); len(items) != 0 {
		t.Errorf("health items = %+v, want none on a device that did not choose Numen Sync", items)
	}
}

func TestRuntime_SignsInAfterEachActionThatChoosesNumenSync(t *testing.T) {
	for name, act := range map[string]func(ctx context.Context, backend *Backend) error{
		"Choose a plan opens the plans": func(ctx context.Context, backend *Backend) error {
			return getError(backend.Subscription.ListPlans(ctx, api.ListPlansRequest{}))
		},
		"the person buys a plan": func(ctx context.Context, backend *Backend) error {
			return getError(backend.Payments.CreateCheckout(ctx, api.CreateCheckoutRequest{Plan: "prod_basic", RequestID: "buy-basic"}))
		},
		"the person links a license key": func(ctx context.Context, backend *Backend) error {
			return getError(backend.Subscription.LinkSubscription(ctx, api.LinkSubscriptionRequest{LicenseKey: "KEY-1234"}))
		},
		"Get a vault from the cloud lists the synced vaults": func(ctx context.Context, backend *Backend) error {
			return getError(backend.Vaults.ListRemoteVaults(ctx, api.ListRemoteVaultsRequest{}))
		},
		"the person opens the shared folders": func(ctx context.Context, backend *Backend) error {
			return getError(backend.ReceivedShares.ListReceived(ctx, api.ListReceivedRequest{}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := newCountingServer(t)
			d := newComputer(t)
			_, backend := d.start(t, server)
			d.awaitChoiceRead(t, 0)
			expectNoRequest(t, server, "before "+name)

			logError(t, act(t.Context(), backend))

			expectSignIn(t, server, 0, "after "+name)
		})
	}
}

func TestRuntime_SignsInAfterARestartOnceNumenSyncIsChosen(t *testing.T) {
	server := newCountingServer(t)
	d := newComputer(t)
	first, backend := d.start(t, server)
	d.awaitChoiceRead(t, 0)
	expectNoRequest(t, server, "before the plans opened")
	logError(t, getError(backend.Subscription.ListPlans(t.Context(), api.ListPlansRequest{})))
	first.stop()
	before := server.countPath(syncv1connect.SignInServiceGetChallengeProcedure)

	d.start(t, server)

	expectSignIn(t, server, before, "after the restart")
}

func TestRuntime_ANewIdentityStartsWithoutTheChoiceOfTheIdentityBefore(t *testing.T) {
	server := newCountingServer(t)
	d := newComputer(t)
	first, backend := d.start(t, server)
	d.awaitChoiceRead(t, 0)
	expectNoRequest(t, server, "before the plans opened")
	logError(t, getError(backend.Subscription.ListPlans(t.Context(), api.ListPlansRequest{})))
	first.stop()
	d.identity.CreateIdentity()
	before := len(server.getPaths())
	reads := d.clock.countWaits(choiceReadInterval)

	d.start(t, server)
	d.awaitChoiceRead(t, reads)

	if paths := server.getPaths()[before:]; len(paths) != 0 {
		t.Errorf("with a new identity the plugin sent %d requests to the sync server, want none: %v", len(paths), paths)
	}
}

func TestRuntime_KeepsTheChoiceForTheServerAddressItWasMadeAt(t *testing.T) {
	chosen, other := newCountingServer(t), newCountingServer(t)
	d := newComputer(t)
	first, backend := d.start(t, chosen)
	d.awaitChoiceRead(t, 0)
	expectNoRequest(t, chosen, "before the plans opened")
	logError(t, getError(backend.Subscription.ListPlans(t.Context(), api.ListPlansRequest{})))
	first.stop()
	reads := d.clock.countWaits(choiceReadInterval)

	d.start(t, other)
	d.awaitChoiceRead(t, reads)

	expectNoRequest(t, other, "at another server address")
}

func TestRuntime_SignsInAfterThePersonApprovesANewDevice(t *testing.T) {
	server := newCountingServer(t)
	d := newComputer(t)
	d.start(t, server)
	d.awaitChoiceRead(t, 0)
	expectNoRequest(t, server, "before the approval")
	phone, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	if err := d.identity.AddDeviceAt(phone.Public(), "Phone", clock.System{}.Now()); err != nil {
		t.Fatal(err)
	}

	expectSignIn(t, server, 0, "after the approval of a new device")
}

// scannedChannel is the channel of a QR code this device scans to join an identity.
const scannedChannel = "0123456789abcdef"

func TestRuntime_SignsInAfterThisDeviceJoinsAnIdentityByAQRCode(t *testing.T) {
	server := newCountingServer(t)
	d := newComputer(t)
	d.start(t, server)
	d.awaitChoiceRead(t, 0)
	expectNoRequest(t, server, "before the QR code was scanned")
	if err := d.identity.ScanLink([]byte(scannedChannel), ""); err != nil {
		t.Fatal(err)
	}

	if err := d.identity.JoinLink(); err != nil {
		t.Fatal(err)
	}

	expectSignIn(t, server, 0, "after the join")
}

func TestRuntime_DoesNotSignInAfterALinkThatEndedWithoutAJoin(t *testing.T) {
	server := newCountingServer(t)
	d := newComputer(t)
	d.start(t, server)
	if err := d.identity.ScanLink([]byte(scannedChannel), ""); err != nil {
		t.Fatal(err)
	}

	if err := d.identity.CloseLink(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the close of the relay channel", func() bool { return server.countPath(syncv1connect.LinkServiceCloseChannelProcedure) > 0 })

	if count := server.countPath(syncv1connect.SignInServiceGetChallengeProcedure); count != 0 {
		t.Errorf("the plugin signed in %d times after a link that ended without a join, want never", count)
	}
}

func TestRuntime_ListsTheCloudVaultsForTheVaultListWithoutSigningIn(t *testing.T) {
	server := newCountingServer(t)
	d := newComputer(t)
	r, _ := d.start(t, server)

	logError(t, getError(newVaultProvider(r).ListRemoteVaults(t.Context())))
	d.awaitChoiceRead(t, 0)

	expectNoRequest(t, server, "after the vault list read the cloud vaults")
}

func getError[T any](_ T, err error) error { return err }

func logError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Logf("the call failed: %v", err)
	}
}

func expectKeeps(t *testing.T, d *computer, want []bool, when string) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(signInLimit)
	for !slices.Equal(d.process.ListKeeps(), want) {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatalf("%s the plugin asked the host %v whether to keep it running, want %v", when, d.process.ListKeeps(), want)
		}
	}
}

func TestRuntime_DoesNotAskTheHostToKeepItRunningWhileNumenSyncIsNotChosen(t *testing.T) {
	d := newComputer(t)
	d.start(t, newCountingServer(t))

	expectKeeps(t, d, []bool{false}, "with an identity and no choice")
	d.awaitChoiceRead(t, 0)
	expectKeeps(t, d, []bool{false}, "after the reads of the choice")
}

func TestRuntime_AsksTheHostToKeepItRunningOnceNumenSyncIsChosen(t *testing.T) {
	d := newComputer(t)
	_, backend := d.start(t, newCountingServer(t))
	expectKeeps(t, d, []bool{false}, "before the plans opened")

	logError(t, getError(backend.Subscription.ListPlans(t.Context(), api.ListPlansRequest{})))

	expectKeeps(t, d, []bool{false, true}, "after the plans opened")
}

func TestRuntime_AsksTheHostToKeepItRunningAfterARestartOnceNumenSyncIsChosen(t *testing.T) {
	d, server := newComputer(t), newCountingServer(t)
	first, backend := d.start(t, server)
	expectKeeps(t, d, []bool{false}, "before the plans opened")
	logError(t, getError(backend.Subscription.ListPlans(t.Context(), api.ListPlansRequest{})))
	expectKeeps(t, d, []bool{false, true}, "after the plans opened")
	first.stop()

	d.start(t, server)

	expectKeeps(t, d, []bool{false, true, true}, "after the restart")
}
