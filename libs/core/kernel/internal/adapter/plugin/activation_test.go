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
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.editor", tmp)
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

	if err := cmd.Process.Signal(os.Kill); !wiretest.IsReaped(err) {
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

	if items := host.Supervision.Health.ListItems(); len(items) != 1 || items[0].PluginID != "org.example.sample" || items[0].Key != plugindomain.HealthKeyStart {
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

func waitForStartWaiters(t *testing.T, host *pluginhost.Host, want int) {
	t.Helper()
	wiretest.WaitUntil(t, "the callers to wait for the start", func() bool { return plugin.CountStartWaiters(host.Management.Activation) == want })
}

func joinTheStart(t *testing.T, start slowStart, host *pluginhost.Host) <-chan activationResult {
	t.Helper()
	wiretest.WaitUntil(t, "the plugin to be launched", func() bool { return start.launches.Load() == 1 })
	result := ensureActiveInBackground(t.Context(), host)
	waitForStartWaiters(t, host, 2)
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
	waitForStartWaiters(t, host, 2)

	cancelFirst()
	cancelSecond()
	receiveActivation(t, first, "first")
	receiveActivation(t, second, "second")

	sup := supervisorOf(host.Management, "org.example.sample")
	wiretest.WaitUntil(t, "the abandoned start to end", func() bool { return sup.GetState() == lifecycle.StateDormant })
	if err := start.process.Signal(os.Kill); !wiretest.IsReaped(err) {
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

func TestEnsureActiveReturnsNoUnconfiguredPluginAfterTheStartLimit(t *testing.T) {
	host := newDiscoveredHost(t)
	policy := lifecycle.DefaultActivationPolicy()
	policy.Timeout = time.Second
	host.Supervision.Processes.SetActivationPolicy(policy)
	probe := setConfiguredStart(t, host)
	settingsDelivery := plugin.GetDelivery(host.Management.Config)
	if err := settingsDelivery.Lock(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := receiveActivation(t, ensureActiveInBackground(t.Context(), host), "first"); got.err == nil {
		t.Fatal("the first caller got the plugin although its settings were never sent")
	}

	settingsDelivery.Unlock()
	got := receiveActivation(t, ensureActiveInBackground(t.Context(), host), "later")

	if got.err != nil {
		t.Fatalf("the later caller did not get the plugin: %v", got.err)
	}
	if probe.count() == 0 {
		t.Fatal("the later caller got a running plugin whose first settings missed the start limit")
	}
}

func TestEnsureActiveReturnsNoStoppedPluginToACallerWaitingForItsFirstSettings(t *testing.T) {
	host := newDiscoveredHost(t)
	policy := lifecycle.DefaultActivationPolicy()
	policy.Timeout = time.Second
	host.Supervision.Processes.SetActivationPolicy(policy)
	setConfiguredStart(t, host)
	settingsDelivery := plugin.GetDelivery(host.Management.Config)
	if err := settingsDelivery.Lock(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(settingsDelivery.Unlock)
	first := ensureActiveInBackground(t.Context(), host)
	wiretest.WaitUntil(t, "the plugin to start", func() bool { return host.Management.Activation.HasEndpoint("org.example.sample") })
	waiting := ensureActiveInBackground(t.Context(), host)

	if got := receiveActivation(t, first, "first"); got.err == nil {
		t.Fatal("the first caller got the plugin although its settings were never sent")
	}
	got := receiveActivation(t, waiting, "waiting")

	if got.err != nil {
		return
	}
	if _, ok := host.Management.Activation.GetPluginIDByToken(got.endpoint.Token); !ok {
		t.Fatal("the waiting caller got the endpoint of a plugin process that was stopped")
	}
}

// The endpoint of the process is known before its start returns, so the wait for the first settings that a
// caller finding the endpoint joins begins before the launch.
func TestEnsureActiveAwaitsTheFirstSettingsFromTheLaunchOfThePlugin(t *testing.T) {
	host := newDiscoveredHost(t)
	launches := holdLaunches(t, host)
	result := startInBackground(t, host, "org.example.sample")
	launch := receive(t, "the launch", launches)

	isAwaiting := plugin.GetDelivery(host.Management.Config).IsAwaitingFirstConfigure("org.example.sample")
	close(launch.proceed)

	if got := receive(t, "the end of the start", result); got.err != nil {
		t.Fatalf("EnsureActive() = %v", got.err)
	}
	if !isAwaiting {
		t.Error("the plugin did not await its first settings while it launched: a caller finding its endpoint before the start ended would get it unconfigured")
	}
}

// heldLaunch is a launch of a plugin process the test holds until it closes proceed: the process, the token the
// host gave it and the port of the server answering for it.
type heldLaunch struct {
	proc    *os.Process
	token   string
	port    int
	proceed chan struct{}
}

func holdLaunches(t *testing.T, host *pluginhost.Host) <-chan heldLaunch {
	t.Helper()
	pingPort := wiretest.ServeHostPing(t)
	launches := make(chan heldLaunch, 4)
	host.Supervision.Processes.SetLauncher(func(ctx context.Context, _ manifest.DiscoveredPlugin, _ int, token string) (*os.Process, io.ReadCloser, error) {
		cmd := wiretest.NewIdleCommand(context.WithoutCancel(ctx))
		if err := cmd.Start(); err != nil {
			return nil, nil, err
		}
		t.Cleanup(func() { wiretest.KillProcess(t, cmd.Process) })
		held := heldLaunch{proc: cmd.Process, token: token, port: pingPort, proceed: make(chan struct{})}
		launches <- held
		<-held.proceed
		return cmd.Process, wiretest.GetReadyOutput(pingPort), nil
	})
	return launches
}

type startResult struct {
	endpoint transport.Endpoint
	err      error
}

func startInBackground(t *testing.T, host *pluginhost.Host, pluginID string) <-chan startResult {
	t.Helper()
	result := make(chan startResult, 1)
	go func() {
		endpoint, err := host.Management.Activation.EnsureActive(context.WithoutCancel(t.Context()), pluginID, getTestHolder())
		result <- startResult{endpoint: endpoint, err: err}
	}()
	return result
}

func receive[T any](t *testing.T, what string, values <-chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

func isClientKept(host *pluginhost.Host, endpoint transport.Endpoint) bool {
	lookup := host.Management.Activation.ClientLookup()
	first, second := lookup.GetClient(endpoint), lookup.GetClient(endpoint)
	return first == second
}

func TestAStartStoppedBeforeTheReadyLineDoesNotAttachItsProcessToTheNextStart(t *testing.T) {
	host := newDiscoveredHost(t)
	launches := holdLaunches(t, host)
	stoppedResult := startInBackground(t, host, "org.example.sample")
	stopped := receive(t, "the launch of the first start", launches)
	if err := host.Management.Teardown.StopPlugin(t.Context(), "org.example.sample"); err != nil {
		t.Fatalf("StopPlugin: %v", err)
	}
	nextResult := startInBackground(t, host, "org.example.sample")
	next := receive(t, "the launch of the start after the stop", launches)

	close(stopped.proceed)
	receive(t, "the end of the stopped start", stoppedResult)
	if pid := supervisorOf(host.Management, "org.example.sample").Child.GetProcessID(); pid == stopped.proc.Pid {
		t.Errorf("the supervisor holds process %d of the stopped start, want none until process %d of the next start is ready", pid, next.proc.Pid)
	}
	close(next.proceed)

	result := receive(t, "the end of the start after the stop", nextResult)
	if result.err != nil {
		t.Fatalf("the start after the stop failed: %v", result.err)
	}
	if result.endpoint.Token != next.token {
		t.Errorf("the start after the stop returned the endpoint with token %q, want %q of its own process", result.endpoint.Token, next.token)
	}
}

func TestAStartAbortedBeforeItsProcessIsAttachedRemovesTheClientOfTheProcess(t *testing.T) {
	host := newDiscoveredHost(t)
	launches := holdLaunches(t, host)
	result := startInBackground(t, host, "org.example.sample")
	aborted := receive(t, "the launch", launches)
	if err := host.Management.Teardown.StopPlugin(t.Context(), "org.example.sample"); err != nil {
		t.Fatalf("StopPlugin: %v", err)
	}

	close(aborted.proceed)

	if got := receive(t, "the end of the aborted start", result); !errors.Is(got.err, lifecycle.ErrActivationAborted) {
		t.Fatalf("EnsureActive() = %v, want %v", got.err, lifecycle.ErrActivationAborted)
	}
	if isClientKept(host, transport.Endpoint{Host: "127.0.0.1", Port: aborted.port, Token: aborted.token}) {
		t.Error("the host keeps the client of the process whose start was aborted")
	}
}
