package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/loops"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/settingswire"
)

func TestRuntimeStart_ReturnsTheLoopsByName(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})

	_, loops := r.start(t.Context(), "http://sync.example.test")

	got := slices.Sorted(maps.Keys(loops))
	want := []string{"chain", "downloads", "lifecycle", "link", "restore", "rotate", "share-invite", "sign-in", "sync", "watch"}
	if !slices.Equal(got, want) {
		t.Errorf("loops = %v, want %v", got, want)
	}
}

func TestRuntimeStart_DownloadsLoop_EndsTheDownloadsOfTheSessionBeforeItReturns(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	backend, loops := r.start(t.Context(), "http://sync.example.test")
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
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	t.Cleanup(r.stop)

	r.configure(map[string]string{settingswire.SettingServer: "http://sync.example.test"})

	if _, err := r.getBackend(); !errors.Is(err, errNotConfigured) {
		t.Errorf("getBackend = %v, want errNotConfigured", err)
	}
}

func TestReadServerAddress_AcceptsHTTPSAndLoopbackHTTPAndRefusesOtherHTTP(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	for address, want := range map[string]string{
		"https://sync.example.test": "https://sync.example.test",
		"http://127.0.0.1:8080":     "http://127.0.0.1:8080",
		"http://sync.example.test":  "",
		"":                          "",
	} {
		if got := r.settings.ReadServerAddress(address); got != want {
			t.Errorf("ReadServerAddress(%q) = %q, want %q", address, got, want)
		}
	}
}

func TestRuntimeConfigure_TurnsOnDemandOnWhenTheSettingIsMissing(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	t.Cleanup(r.stop)

	r.configure(map[string]string{})

	if !r.isOnDemand.IsOn() {
		t.Error("on demand is off, want on by default")
	}
}

func TestRuntimeConfigure_TurnsOnDemandOffWithTheSetting(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	t.Cleanup(r.stop)

	r.configure(map[string]string{settingOnDemand: "false"})

	if r.isOnDemand.IsOn() {
		t.Error("on demand is on, want off")
	}
}

func TestGetSessionOptions_DifferWhenOnDemandChanges(t *testing.T) {
	t.Parallel()
	on := getSessionOptions(map[string]string{settingOnDemand: "true"})
	off := getSessionOptions(map[string]string{settingOnDemand: "false"})

	if on == off {
		t.Error("options of both settings are equal, want the sync loops to restart on the change")
	}
	if getSessionOptions(map[string]string{}) != on {
		t.Error("a missing setting differs from true, want on by default")
	}
}

func TestNewRuntime_SetsDefaultIntervalRemovalDelayAndWakeBuffer(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	if got := r.interval.Get(); got != 30*time.Second {
		t.Errorf("default interval = %v, want 30s", got)
	}
	if got := r.removal.Get(); got != 60*time.Second {
		t.Errorf("default removal delay = %v, want 60s", got)
	}
	if got := cap(r.wakes.WatchVaults()); got != 16 {
		t.Errorf("wake buffer cap = %d, want 16", got)
	}
}

func TestRuntimeWake_DeliversVaultIDToChannel(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	r.wake(domain.VaultID("v-1"))
	select {
	case got := <-r.wakes.WatchVaults():
		if got != domain.VaultID("v-1") {
			t.Fatalf("wake vault = %q, want v-1", got)
		}
	default:
		t.Fatal("expected wake channel to receive vault ID")
	}
}

func TestRuntimeConfigure_UpdatesSettingsStartsBackendAndStopClearsIt(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	stub := &Backend{}
	r.session = loops.NewSupervisor(func(context.Context, string) (*Backend, map[string]func(context.Context) error) {
		return stub, nil
	})
	t.Cleanup(r.stop)

	r.configure(map[string]string{
		settingForeground:             "true",
		settingInterval:               "45",
		settingRemovalDelay:           "90",
		settingReceivedFolder:         "Inbox",
		settingswire.SettingEpochRoot: "root-a",
		settingswire.SettingServer:    "https://sync.example.test",
	})

	if !r.isForeground.IsOn() {
		t.Error("isForeground = false, want true")
	}
	if got := r.interval.Get(); got != 45*time.Second {
		t.Errorf("interval = %v, want 45s", got)
	}
	if got := r.removal.Get(); got != 90*time.Second {
		t.Errorf("removal = %v, want 90s", got)
	}
	if got := r.received.Get(); got != "Inbox" {
		t.Errorf("received = %q, want Inbox", got)
	}
	if got := r.epochRoot.Get(); got != "root-a" {
		t.Errorf("epochRoot = %q, want root-a", got)
	}
	gotBackend, err := r.getBackend()
	if err != nil || gotBackend != stub {
		t.Fatalf("getBackend = (%v, %v), want (%v, nil)", gotBackend, err, stub)
	}

	r.configure(map[string]string{settingForeground: "false"})
	if r.isForeground.IsOn() {
		t.Error("isForeground = true, want false")
	}

	r.configure(map[string]string{settingswire.SettingServer: "https://sync.example.test"})
	r.stop()
	if _, err := r.getBackend(); !errors.Is(err, errNotConfigured) {
		t.Fatalf("getBackend after stop = %v, want errNotConfigured", err)
	}
}

func TestRuntimeStart_WiresLifecycleAndBlocksDownloadsAndLifecycleUntilCanceled(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	backend, loopMap := r.start(t.Context(), "http://sync.example.test")
	if backend.life == nil {
		t.Fatal("expected backend.life to be set")
	}

	for _, name := range []string{"downloads", "lifecycle"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				done := make(chan error, 1)
				go func() {
					done <- loopMap[name](ctx)
				}()
				synctest.Wait()
				select {
				case err := <-done:
					t.Fatalf("%s loop returned before cancel: %v", name, err)
				default:
				}
				cancel()
				if err := <-done; !errors.Is(err, context.Canceled) {
					t.Fatalf("%s loop error = %v, want context.Canceled", name, err)
				}
			})
		})
	}
}

func TestRuntimeHelpers_ConstructLinkCourierRotateDepsAndHealth(t *testing.T) {
	t.Parallel()
	p := parts{clock: clock.System{}, state: hoststore.New(nil)}
	if got := p.newLinkCourier("https://sync.example.test"); got == nil {
		t.Error("newLinkCourier returned nil")
	}
	if got := p.getHealth(); got == nil {
		t.Error("getHealth returned nil")
	}
	got := rotateDeps(syncvault.Deps{CatalogFormat: cloud.CatalogFormat{}, Random: loops.NewRandom()})
	if got.Format == nil || got.Random == nil {
		t.Errorf("rotateDeps returned zero fields: %+v", got)
	}
}
