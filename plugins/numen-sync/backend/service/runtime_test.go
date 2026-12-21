package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/loops"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/settingswire"
)

func TestRuntimeStart_ReturnsTheLoopsByName(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})

	_, loops := r.start(t.Context(), loops.Addresses{Sync: "http://sync.example.test", SignIn: "http://account.example.test"})

	got := slices.Sorted(maps.Keys(loops))
	want := []string{"downloads", "lifecycle"}
	if assembly.IsSharingBuilt {
		want = append(want, "share-invite")
	}
	if !slices.Equal(got, want) {
		t.Errorf("loops = %v, want %v", got, want)
	}
}

func TestRuntimeStart_DownloadsLoop_EndsTheDownloadsOfTheSessionBeforeItReturns(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	backend, loops := r.start(t.Context(), loops.Addresses{Sync: "http://sync.example.test", SignIn: "http://account.example.test"})
	ctx, stop := context.WithCancel(t.Context())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		if err := loops["downloads"](ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("the downloads loop returned %v, want context.Canceled", err)
		}
	}()

	stop()
	<-finished

	_, err := backend.Downloads.FetchFile(t.Context(), api.FetchFileRequest{VaultID: "v-1", Path: "Books/Guide.pdf"})
	if !errors.Is(err, fetchfile.ErrClosed) {
		t.Errorf("a download after the session ended returned %v, want ErrClosed", err)
	}
}

func TestRuntimeConfigure_RunsNoSessionOverPlainHTTPToAnotherHost(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	t.Cleanup(r.stop)

	r.configure(map[string]string{settingswire.SettingServer: "http://sync.example.test", settingswire.SettingSignInServer: "https://account.example.test"})

	if _, err := r.getBackend(); !errors.Is(err, errNotConfigured) {
		t.Errorf("getBackend = %v, want errNotConfigured", err)
	}
}

func TestReadServerAddress_AcceptsHTTPSAndLoopbackHTTPAndRefusesOtherHTTP(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	for address, want := range map[string]string{
		"https://sync.example.test": "https://sync.example.test",
		"http://127.0.0.1:8080":     "http://127.0.0.1:8080",
		"http://sync.example.test":  "",
		"":                          "",
	} {
		for _, setting := range []string{settingswire.SettingServer, settingswire.SettingSignInServer} {
			if got := r.settings.ReadServerAddress(setting, address); got != want {
				t.Errorf("ReadServerAddress(%s, %q) = %q, want %q", setting, address, got, want)
			}
		}
	}
}

func TestRuntimeConfigure_RunsNoSessionOverAPlainHTTPSignInServerOnAnotherHost(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	t.Cleanup(r.stop)

	r.configure(map[string]string{settingswire.SettingServer: "https://sync.example.test", settingswire.SettingSignInServer: "http://account.example.test"})

	if _, err := r.getBackend(); !errors.Is(err, errNotConfigured) {
		t.Errorf("getBackend = %v, want errNotConfigured", err)
	}
}

func TestRuntimeConfigure_StartsTheSessionAgainWhenOnlyTheSignInServerChanges(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	var started []loops.Addresses
	r.session = loops.NewSupervisor(func(_ context.Context, addresses loops.Addresses) (*Backend, map[string]func(context.Context) error) {
		started = append(started, addresses)
		return &Backend{}, nil
	})
	t.Cleanup(r.stop)

	r.configure(map[string]string{settingswire.SettingServer: "https://sync.example.test", settingswire.SettingSignInServer: "https://account.example.test"})
	r.configure(map[string]string{settingswire.SettingServer: "https://sync.example.test", settingswire.SettingSignInServer: "https://account.example.test"})
	r.configure(map[string]string{settingswire.SettingServer: "https://sync.example.test", settingswire.SettingSignInServer: "https://sign-in.example.test"})

	want := []loops.Addresses{
		{Sync: "https://sync.example.test", SignIn: "https://account.example.test"},
		{Sync: "https://sync.example.test", SignIn: "https://sign-in.example.test"},
	}
	if !slices.Equal(started, want) {
		t.Errorf("the session started over %v, want %v", started, want)
	}
}

func TestRuntimeConfigure_TurnsOnDemandOnWhenTheSettingIsMissing(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	t.Cleanup(r.stop)

	r.configure(map[string]string{})

	if !r.options.IsOnDemand() {
		t.Error("on demand is off, want on by default")
	}
}

func TestRuntimeConfigure_TurnsOnDemandOffWithTheSetting(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	t.Cleanup(r.stop)

	r.configure(map[string]string{settingswire.SettingOnDemand: "false"})

	if r.options.IsOnDemand() {
		t.Error("on demand is on, want off")
	}
}

func TestNewRuntime_SetsDefaultIntervalAndRemovalDelay(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	if got := r.options.GetInterval(); got != time.Minute {
		t.Errorf("default interval = %v, want 1m", got)
	}
	if got := r.options.GetRemovalDelay(); got != 60*time.Second {
		t.Errorf("default removal delay = %v, want 60s", got)
	}
}

func TestRuntimeWake_NamesTheVaultWhoseFilesChanged(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	r.wake(domain.VaultID("v-1"))
	select {
	case <-r.wakes.WatchWakes():
	default:
		t.Fatal("the loop was not woken")
	}
	if got := r.wakes.TakeWakes(true).Changed; len(got) != 1 || got[0] != "v-1" {
		t.Fatalf("changed vaults = %v, want v-1", got)
	}
}

func TestRuntimeConfigure_UpdatesSettingsStartsBackendAndStopClearsIt(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	stub := &Backend{}
	r.session = loops.NewSupervisor(func(context.Context, loops.Addresses) (*Backend, map[string]func(context.Context) error) {
		return stub, nil
	})
	t.Cleanup(r.stop)

	r.configure(map[string]string{
		settingswire.SettingInterval:       "75",
		settingswire.SettingRemovalDelay:   "90",
		settingswire.SettingReceivedFolder: "Inbox",
		settingswire.SettingEpochRoot:      "root-a",
		settingswire.SettingServer:         "https://sync.example.test",
		settingswire.SettingSignInServer:   "https://account.example.test",
	})

	if got := r.options.GetInterval(); got != 75*time.Second {
		t.Errorf("interval = %v, want 75s", got)
	}
	if got := r.options.GetRemovalDelay(); got != 90*time.Second {
		t.Errorf("removal = %v, want 90s", got)
	}
	if got := r.options.GetReceivedFolder(); got != "Inbox" {
		t.Errorf("received = %q, want Inbox", got)
	}
	if got := r.options.GetEpochRoot(); got != "root-a" {
		t.Errorf("epochRoot = %q, want root-a", got)
	}
	gotBackend, err := r.getBackend()
	if err != nil || gotBackend != stub {
		t.Fatalf("getBackend = (%v, %v), want (%v, nil)", gotBackend, err, stub)
	}

	r.configure(map[string]string{settingswire.SettingServer: "https://sync.example.test", settingswire.SettingSignInServer: "https://account.example.test"})
	r.stop()
	if _, err := r.getBackend(); !errors.Is(err, errNotConfigured) {
		t.Fatalf("getBackend after stop = %v, want errNotConfigured", err)
	}
}

func TestRuntimeHelpers_ConstructRotateDeps(t *testing.T) {
	t.Parallel()
	got := groups.Keys{CatalogFormat: cloud.CatalogFormat{}, Random: loops.NewRandom()}.NewRotateDeps()
	if got.Format == nil || got.Random == nil {
		t.Errorf("NewRotateDeps returned zero fields: %+v", got)
	}
}
