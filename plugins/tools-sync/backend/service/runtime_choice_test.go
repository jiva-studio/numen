package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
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
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/besthealth"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hostvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/logging"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/vaultnames"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/settingswire"
)

// quietPeriod is how long a runtime runs before a test reads what it sent: every loop runs its first round at once.
const quietPeriod = 2 * time.Second

// signInLimit is how long a test waits for a sign-in that an action of the person starts.
const signInLimit = 3 * time.Second

// countingServer is a sync server that answers every request with 503 and counts the requests by path.
type countingServer struct {
	URL   string
	mu    sync.Mutex
	paths []string
}

func newCountingServer(t *testing.T) *countingServer {
	t.Helper()
	s := &countingServer{URL: "", mu: sync.Mutex{}, paths: nil}
	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.paths = append(s.paths, r.URL.Path)
		s.mu.Unlock()
		http.Error(w, "the sync server of the test answers nothing", http.StatusServiceUnavailable)
	}))
	t.Cleanup(served.Close)
	s.URL = served.URL
	return s
}

func (s *countingServer) getPaths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.paths)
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
	client, healthClient := account.NewClient(accountEndpoint), health.NewClient(healthEndpoint)
	vaults := hostvault.New(host.NewHost(hostEndpoint), host.NewStoreClient(hostEndpoint), vaultnames.New())
	return &computer{
		identity: fake, health: healthHost, process: processHost,
		parts: parts{
			identity: accountadapter.New(client), client: client, health: healthClient, reports: besthealth.New(healthClient, logging.Warn), clock: clock.System{},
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
	wall := clock.System{}
	deadline := wall.Now().Add(signInLimit)
	for server.countPath(syncv1connect.SignInServiceGetChallengeProcedure) <= after {
		if wall.Now().After(deadline) {
			t.Fatalf("%s the plugin did not sign in to the sync server within %v; requests: %v", when, signInLimit, server.getPaths())
		}
		time.Sleep(10 * time.Millisecond)
	}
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
	_, backend := newComputer(t).start(t, server)
	ctx := t.Context()

	logError(t, getError(backend.Vaults.GetStatus(ctx, api.GetStatusRequest{})))
	logError(t, getError(backend.Subscription.GetSubscription(ctx, api.GetSubscriptionRequest{})))
	logError(t, getError(backend.Account.GetAccountState(ctx, api.GetAccountStateRequest{})))
	logError(t, getError(backend.Vaults.ListVaults(ctx, api.ListVaultsRequest{})))
	time.Sleep(quietPeriod)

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

	time.Sleep(quietPeriod)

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
			return getError(backend.Payments.CreateCheckout(ctx, api.CreateCheckoutRequest{Plan: "prod_basic"}))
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
			_, backend := newComputer(t).start(t, server)
			time.Sleep(quietPeriod)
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
	time.Sleep(quietPeriod)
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
	time.Sleep(quietPeriod)
	expectNoRequest(t, server, "before the plans opened")
	logError(t, getError(backend.Subscription.ListPlans(t.Context(), api.ListPlansRequest{})))
	first.stop()
	d.identity.CreateIdentity()
	before := len(server.getPaths())

	d.start(t, server)
	time.Sleep(quietPeriod)

	if paths := server.getPaths()[before:]; len(paths) != 0 {
		t.Errorf("with a new identity the plugin sent %d requests to the sync server, want none: %v", len(paths), paths)
	}
}

func TestRuntime_KeepsTheChoiceForTheServerAddressItWasMadeAt(t *testing.T) {
	chosen, other := newCountingServer(t), newCountingServer(t)
	d := newComputer(t)
	first, backend := d.start(t, chosen)
	time.Sleep(quietPeriod)
	expectNoRequest(t, chosen, "before the plans opened")
	logError(t, getError(backend.Subscription.ListPlans(t.Context(), api.ListPlansRequest{})))
	first.stop()

	d.start(t, other)
	time.Sleep(quietPeriod)

	expectNoRequest(t, other, "at another server address")
}

func TestRuntime_SignsInAfterThePersonApprovesANewDevice(t *testing.T) {
	server := newCountingServer(t)
	d := newComputer(t)
	d.start(t, server)
	time.Sleep(quietPeriod)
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
	time.Sleep(quietPeriod)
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
	time.Sleep(quietPeriod)

	if count := server.countPath(syncv1connect.SignInServiceGetChallengeProcedure); count != 0 {
		t.Errorf("the plugin signed in %d times after a link that ended without a join, want never", count)
	}
}

func TestRuntime_ListsTheCloudVaultsForTheVaultListWithoutSigningIn(t *testing.T) {
	server := newCountingServer(t)
	r, _ := newComputer(t).start(t, server)

	logError(t, getError(newVaultProvider(r).ListRemoteVaults(t.Context())))
	time.Sleep(quietPeriod)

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
	wall := clock.System{}
	deadline := wall.Now().Add(signInLimit)
	for !slices.Equal(d.process.ListKeeps(), want) {
		if wall.Now().After(deadline) {
			t.Fatalf("%s the plugin asked the host %v whether to keep it running, want %v", when, d.process.ListKeeps(), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRuntime_DoesNotAskTheHostToKeepItRunningWhileNumenSyncIsNotChosen(t *testing.T) {
	d := newComputer(t)
	d.start(t, newCountingServer(t))

	expectKeeps(t, d, []bool{false}, "with an identity and no choice")
	time.Sleep(quietPeriod)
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
