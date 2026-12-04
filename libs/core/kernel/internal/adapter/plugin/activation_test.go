package plugin_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func newDiscoveredHost(t *testing.T) *pluginhost.Host {
	t.Helper()
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)
	host := pluginhost.New(testsupport.GetMachine(), "desktop.editor", tmp)
	if err := host.Management.Discovery.Discover(); err != nil {
		t.Fatalf("Discover failed: %v", err)
	}
	return host
}

func TestEnsureActive_KillsProcessAtActivationTimeout(t *testing.T) {
	host := newDiscoveredHost(t)
	policy := lifecycle.DefaultActivationPolicy()
	policy.Timeout = 50 * time.Millisecond
	host.Supervision.Processes.SetActivationPolicy(policy)

	cmd := wiretest.NewIdleCommand(t.Context())
	if err := cmd.Start(); err != nil {
		t.Fatalf("start mock proc failed: %v", err)
	}
	t.Cleanup(func() { wiretest.KillProcess(t, cmd.Process) })
	silent, writer := io.Pipe()
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Errorf("close pipe: %v", err)
		}
	})
	host.Supervision.Processes.SetLauncher(func(_ context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		return cmd.Process, silent, nil
	})

	_, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder())
	if !errors.Is(err, transport.ErrHandshakeTimeout) {
		t.Fatalf("expected a handshake timeout, got %v", err)
	}

	if err := cmd.Process.Signal(os.Kill); !errors.Is(err, os.ErrProcessDone) {
		t.Fatalf("expected the silent process to be killed and reaped, got %v", err)
	}
	if state := supervisorOf(host.Management, "org.example.sample").GetState(); state != lifecycle.StateDormant {
		t.Fatalf("expected StateDormant, got %v", state)
	}
}

func failLaunchingCounting(launches *int) supervision.Launcher {
	return func(_ context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		*launches++
		return nil, nil, errors.New("exec format error")
	}
}

func TestAPluginWhoseStartFailedIsStartedAgainOnItsNextUseAtOnce(t *testing.T) {
	host := newDiscoveredHost(t)
	launches := 0
	host.Supervision.Processes.SetLauncher(failLaunchingCounting(&launches))

	for range 3 {
		if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err == nil {
			t.Fatal("expected the start to fail")
		}
	}

	if launches != 3 {
		t.Fatalf("expected a launch for each use, got %d", launches)
	}
}

func TestAFailedStartIsListedOnceAndShownWithItsReason(t *testing.T) {
	host := newDiscoveredHost(t)
	launches := 0
	host.Supervision.Processes.SetLauncher(failLaunchingCounting(&launches))

	for range 2 {
		if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err == nil {
			t.Fatal("expected the start to fail")
		}
	}

	if items := host.Supervision.Health.List(); len(items) != 1 || items[0].PluginID != "org.example.sample" || items[0].Key != plugindomain.HealthKeyStart {
		t.Fatalf("expected one start item for the plugin, got %+v", items)
	}
	status, ok := host.Management.Registry.GetPluginStatus("org.example.sample")
	if !ok || !status.Failed || status.FailureReason == "" {
		t.Fatalf("expected a failed status with a reason, got %+v", status)
	}
}

func TestACanceledCallerDoesNotRecordAFailedStart(t *testing.T) {
	host := newDiscoveredHost(t)
	host.Supervision.Processes.SetLauncher(func(_ context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		return nil, nil, errors.New("canceled")
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := host.Management.Activation.EnsureActive(ctx, "org.example.sample", getTestHolder()); err == nil {
		t.Fatal("expected the activation to fail")
	}
	if supervisorOf(host.Management, "org.example.sample").Failure.IsFailed() {
		t.Fatal("a canceled caller recorded a failed start")
	}
}

type slowStart struct {
	process  *os.Process
	ready    *io.PipeWriter
	launches *atomic.Int32
}

func setSlowStart(t *testing.T, host *pluginhost.Host) slowStart {
	t.Helper()
	cmd := wiretest.NewIdleCommand(t.Context())
	if err := cmd.Start(); err != nil {
		t.Fatalf("start mock proc failed: %v", err)
	}
	t.Cleanup(func() { wiretest.KillProcess(t, cmd.Process) })
	stdout, ready := io.Pipe()
	t.Cleanup(func() {
		if err := ready.Close(); err != nil {
			t.Errorf("close pipe: %v", err)
		}
	})
	var launches atomic.Int32
	host.Supervision.Processes.SetLauncher(func(_ context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		if launches.Add(1) > 1 {
			return nil, nil, errors.New("the plugin was launched a second time")
		}
		return cmd.Process, stdout, nil
	})
	return slowStart{process: cmd.Process, ready: ready, launches: &launches}
}

type activationResult struct {
	endpoint transport.Endpoint
	err      error
}

func ensureActiveInBackground(ctx context.Context, host *pluginhost.Host) <-chan activationResult {
	result := make(chan activationResult, 1)
	go func() {
		endpoint, err := host.Management.Activation.EnsureActive(ctx, "org.example.sample", getTestHolder())
		result <- activationResult{endpoint: endpoint, err: err}
	}()
	return result
}

func receiveActivation(t *testing.T, result <-chan activationResult, caller string) activationResult {
	t.Helper()
	select {
	case got := <-result:
		return got
	case <-time.After(5 * time.Second):
		t.Fatalf("the %s caller did not return", caller)
		return activationResult{}
	}
}

func joinTheStart(t *testing.T, start slowStart, host *pluginhost.Host) <-chan activationResult {
	t.Helper()
	wiretest.WaitUntil(t, "the plugin to be launched", func() bool { return start.launches.Load() == 1 })
	result := ensureActiveInBackground(t.Context(), host)
	time.Sleep(100 * time.Millisecond)
	return result
}

func TestEnsureActiveKeepsTheStartForAnotherCaller(t *testing.T) {
	host := newDiscoveredHost(t)
	start := setSlowStart(t, host)
	pingPort := wiretest.ServeHostPing(t)
	firstCtx, cancelFirst := context.WithCancel(t.Context())
	first := ensureActiveInBackground(firstCtx, host)
	second := joinTheStart(t, start, host)

	cancelFirst()
	receiveActivation(t, first, "first")
	_, writeErr := fmt.Fprintf(start.ready, "NUMEN_READY port=%d\n", pingPort)

	got := receiveActivation(t, second, "second")
	if got.err != nil {
		t.Fatalf("the second caller lost the shared start when the first caller was canceled: %v (ready line: %v)", got.err, writeErr)
	}
	if got.endpoint.Port != pingPort {
		t.Fatalf("expected the endpoint of the started plugin on port %d, got %+v", pingPort, got.endpoint)
	}
	if state := supervisorOf(host.Management, "org.example.sample").GetState(); state != lifecycle.StateActive {
		t.Fatalf("expected the plugin to run, got %v", state)
	}
}

func TestEnsureActiveReturnsTheCancellationOfACanceledCaller(t *testing.T) {
	host := newDiscoveredHost(t)
	start := setSlowStart(t, host)
	ctx, cancel := context.WithCancel(t.Context())
	result := ensureActiveInBackground(ctx, host)
	wiretest.WaitUntil(t, "the plugin to be launched", func() bool { return start.launches.Load() == 1 })

	cancel()
	got := receiveActivation(t, result, "canceled")
	if !errors.Is(got.err, context.Canceled) || errors.Is(got.err, transport.ErrHandshakeTimeout) {
		t.Fatalf("expected the caller's own cancellation, got %v", got.err)
	}
}

func TestEnsureActiveStopsAStartThatEveryCallerLeft(t *testing.T) {
	host := newDiscoveredHost(t)
	start := setSlowStart(t, host)
	firstCtx, cancelFirst := context.WithCancel(t.Context())
	first := ensureActiveInBackground(firstCtx, host)
	wiretest.WaitUntil(t, "the plugin to be launched", func() bool { return start.launches.Load() == 1 })
	secondCtx, cancelSecond := context.WithCancel(t.Context())
	second := ensureActiveInBackground(secondCtx, host)
	time.Sleep(100 * time.Millisecond)

	cancelFirst()
	cancelSecond()
	receiveActivation(t, first, "first")
	receiveActivation(t, second, "second")

	sup := supervisorOf(host.Management, "org.example.sample")
	wiretest.WaitUntil(t, "the abandoned start to end", func() bool { return sup.GetState() == lifecycle.StateDormant })
	if err := start.process.Signal(os.Kill); !errors.Is(err, os.ErrProcessDone) {
		t.Fatalf("expected the process of the abandoned start to be stopped, got %v", err)
	}
}

func setConfiguredStart(t *testing.T, host *pluginhost.Host) *configured {
	t.Helper()
	probe := &configured{}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewPluginLifecycleServiceHandler(probe))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	port := wiretest.GetPort(t, server)
	host.Supervision.Processes.SetLauncher(func(ctx context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		cmd := wiretest.NewIdleCommand(context.WithoutCancel(ctx))
		if err := cmd.Start(); err != nil {
			return nil, nil, err
		}
		t.Cleanup(func() { wiretest.KillProcess(t, cmd.Process) })
		stdout, ready := io.Pipe()
		go func() {
			if _, err := fmt.Fprintf(ready, "NUMEN_READY port=%d\n", port); err != nil {
				_ = ready.CloseWithError(err)
			}
		}()
		return cmd.Process, stdout, nil
	})
	return probe
}

func TestActivationConfiguresThePluginWhenTheCallerCancels(t *testing.T) {
	host := newDiscoveredHost(t)
	probe := setConfiguredStart(t, host)
	settingsDelivery := plugin.GetDelivery(host.Management.Config)
	if err := settingsDelivery.Lock(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	first := ensureActiveInBackground(ctx, host)
	sup := supervisorOf(host.Management, "org.example.sample")
	wiretest.WaitUntil(t, "the plugin to start", func() bool { return sup.GetState() == lifecycle.StateActive })

	cancel()
	select {
	case <-first:
	case <-time.After(500 * time.Millisecond):
	}
	settingsDelivery.Unlock()
	got := receiveActivation(t, ensureActiveInBackground(t.Context(), host), "later")

	if got.err != nil {
		t.Fatalf("the later caller did not get the plugin: %v", got.err)
	}
	if probe.count() == 0 {
		t.Fatal("the later caller got a running plugin that never received its settings")
	}
}
