package plugin_test

import (
	"context"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"connectrpc.com/connect"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

type testCloser struct {
	mu       sync.Mutex
	isClosed bool
}

func (c *testCloser) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.isClosed = true
	return nil
}

func (c *testCloser) getIsClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isClosed
}

type testLifecycleHandler struct {
	wiretest.PluginLifecycle
	mu             sync.Mutex
	shutdownCalled bool
	onShutdown     func()
}

func (h *testLifecycleHandler) Shutdown(
	_ context.Context,
	_ *connect.Request[v1.ShutdownRequest],
) (*connect.Response[v1.ShutdownResponse], error) {
	h.mu.Lock()
	h.shutdownCalled = true
	onShutdown := h.onShutdown
	h.mu.Unlock()
	if onShutdown != nil {
		onShutdown()
	}
	return connect.NewResponse(&v1.ShutdownResponse{}), nil
}

func (h *testLifecycleHandler) isShutdownCalled() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.shutdownCalled
}

func TestHostEvictIdleSendsRPCShutdownAndClosesStdin(t *testing.T) {
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)

	clock := testsupport.NewClock()
	host := newDiscoveredHostAt(t, clock, tmp)

	handler := &testLifecycleHandler{}
	serverPort := serveLifecycle(t, handler)

	cmd := wiretest.StartSleepProcess(t)

	handler.onShutdown = func() {
		wiretest.Kill(t, cmd)
	}

	host.Supervision.Processes.SetLauncher(launchProcessAt(cmd, serverPort))

	ctx := t.Context()
	endpoint, err := host.Management.Activation.EnsureActive(ctx, "org.example.sample", getTestHolder())
	if err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}
	if endpoint.Port != serverPort {
		t.Fatalf("expected port %d, got %d", serverPort, endpoint.Port)
	}

	closer := &testCloser{}
	host.Supervision.Processes.HoldStdin("org.example.sample", cmd.Process.Pid, closer)

	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())

	clock.Advance(1050 * time.Millisecond)

	evicted := host.Management.Teardown.EvictIdle(ctx, 0, 500*time.Millisecond)
	if len(evicted) != 1 || evicted[0] != "org.example.sample" {
		t.Fatalf("expected org.example.sample to be evicted, got %v", evicted)
	}

	if !handler.isShutdownCalled() {
		t.Error("expected PluginLifecycleService.Shutdown RPC to be sent")
	}

	if !closer.getIsClosed() {
		t.Error("expected stdin closer to be closed on eviction")
	}

	stdinExists := host.Supervision.Processes.CountStdins() > 0
	if stdinExists {
		t.Error("expected stdin pipe to be deleted from host.stdins")
	}

	sup := supervisorOf(host.Management, "org.example.sample")
	if sup.GetState() != lifecycle.StateDormant {
		t.Errorf("expected StateDormant, got %v", sup.GetState())
	}
}

func TestHostTeardownAllSendsRPCShutdownAndClosesStdin(t *testing.T) {
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)

	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)

	handler := &testLifecycleHandler{}
	serverPort := serveLifecycle(t, handler)

	cmd := wiretest.StartSleepProcess(t)

	handler.onShutdown = func() {
		wiretest.Kill(t, cmd)
	}

	host.Supervision.Processes.SetLauncher(launchProcessAt(cmd, serverPort))

	ctx := t.Context()
	if _, err := host.Management.Activation.EnsureActive(ctx, "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}

	closer := &testCloser{}
	host.Supervision.Processes.HoldStdin("org.example.sample", cmd.Process.Pid, closer)

	if err := host.Management.Teardown.TeardownAll(ctx, 500*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}

	if !handler.isShutdownCalled() {
		t.Error("expected PluginLifecycleService.Shutdown RPC to be sent during TeardownAll")
	}

	if !closer.getIsClosed() {
		t.Error("expected stdin closer to be closed during TeardownAll")
	}

	stdinCount := host.Supervision.Processes.CountStdins()
	if stdinCount != 0 {
		t.Errorf("expected empty host.stdins, got %d entries", stdinCount)
	}
}

func TestHostEvictIdleNonBlocking(t *testing.T) {
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)

	clock := testsupport.NewClock()
	host := newDiscoveredHostAt(t, clock, tmp)

	handler := &testLifecycleHandler{}
	serverPort := serveLifecycle(t, handler)

	cmd := wiretest.StartSleepProcess(t)

	rpcReceived := make(chan struct{})
	releaseShutdown := make(chan struct{})
	handler.onShutdown = func() {
		close(rpcReceived)
		<-releaseShutdown
		wiretest.Kill(t, cmd)
	}

	host.Supervision.Processes.SetLauncher(launchProcessAt(cmd, serverPort))

	ctx := t.Context()
	if _, err := host.Management.Activation.EnsureActive(ctx, "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}

	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())

	clock.Advance(1050 * time.Millisecond)

	isDone := make(chan struct{})
	go func() {
		defer close(isDone)
		_ = host.Management.Teardown.EvictIdle(ctx, 0, 1*time.Second)
	}()

	<-rpcReceived

	lookedUp := make(chan struct{})
	go func() {
		plugin.GetSupervisors(host.Management.Registry).Get("org.example.sample")
		close(lookedUp)
	}()
	select {
	case <-lookedUp:
	case <-time.After(time.Second):
		t.Fatal("expected the supervisors to be unlocked while EvictIdle is tearing down")
	}

	close(releaseShutdown)
	<-isDone
}

func startSleepLauncher(t *testing.T, started *atomic.Int32, procs *[]*os.Process) supervision.Launcher {
	t.Helper()
	pingPort := wiretest.ServeHostPing(t)
	var mu sync.Mutex
	return func(ctx context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		cmd := wiretest.NewIdleCommand(context.WithoutCancel(ctx))
		if err := cmd.Start(); err != nil {
			return nil, nil, err
		}
		t.Cleanup(func() { wiretest.KillProcess(t, cmd.Process) })
		mu.Lock()
		if procs != nil {
			*procs = append(*procs, cmd.Process)
		}
		mu.Unlock()
		started.Add(1)
		return cmd.Process, wiretest.GetReadyOutput(pingPort), nil
	}
}

func TestACrashedPluginIsStartedAgainAfterAConsumerReleasesIt(t *testing.T) {
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)
	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)
	var started atomic.Int32
	var procs []*os.Process
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, &procs))

	first, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder())
	if err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}
	sup := supervisorOf(host.Management, "org.example.sample")
	wiretest.KillProcess(t, procs[0])
	wiretest.WaitUntil(t, "the crashed plugin to become dormant", func() bool {
		_, hasEndpoint := plugin.GetSupervisors(host.Management.Registry).GetEndpoint("org.example.sample")
		return sup.GetState() == lifecycle.StateDormant && !hasEndpoint
	})

	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
	if sup.GetState() != lifecycle.StateDormant {
		t.Fatalf("Release moved a crashed plugin to %v", sup.GetState())
	}

	second, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder())
	if err != nil {
		t.Fatalf("EnsureActive after crash failed: %v", err)
	}
	if second.Port == 0 || second.Token == "" || second.Token == first.Token {
		t.Fatalf("expected a fresh running endpoint, got %+v", second)
	}
	if started.Load() != 2 {
		t.Fatalf("expected the plugin to be launched twice, got %d", started.Load())
	}
	if err := host.Management.Teardown.TeardownAll(t.Context(), 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}

func TestAcquireAndReleaseDoNothingWithoutARunningProcess(t *testing.T) {
	sup := lifecycle.New(nil)
	if sup.Acquire(lifecycle.Lease{Kind: lifecycle.UseLease, Holder: getTestHolder()}, testsupport.GetMachine().Now()) {
		t.Fatal("Acquire held a dormant supervisor")
	}
	sup.Release(lifecycle.Lease{Kind: lifecycle.UseLease, Holder: getTestHolder()}, testsupport.GetMachine().Now())
	if sup.GetState() != lifecycle.StateDormant {
		t.Fatalf("Release moved a dormant supervisor to %v", sup.GetState())
	}
	sup.SetActivating(plugindomain.Holder{})
	if sup.Acquire(lifecycle.Lease{Kind: lifecycle.UseLease, Holder: getTestHolder()}, testsupport.GetMachine().Now()) {
		t.Fatal("Acquire held an activating supervisor")
	}
	sup.Release(lifecycle.Lease{Kind: lifecycle.UseLease, Holder: getTestHolder()}, testsupport.GetMachine().Now())
	if sup.GetState() != lifecycle.StateActivating {
		t.Fatalf("Release moved an activating supervisor to %v", sup.GetState())
	}
}

func TestEnsureActiveRetiresARunningProcessWhoseEndpointIsMissing(t *testing.T) {
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)
	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)
	var started atomic.Int32
	var procs []*os.Process
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, &procs))

	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}
	dropEndpoint(host.Management, "org.example.sample")
	sup := supervisorOf(host.Management, "org.example.sample")
	firstExit := sup.GetExitSignal()

	endpoint, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder())
	if err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}
	if supervision.IsNoEndpoint(endpoint) {
		t.Fatal("EnsureActive returned an empty endpoint")
	}
	if started.Load() != 2 {
		t.Fatalf("expected a replacement launch, got %d launches", started.Load())
	}
	select {
	case <-firstExit:
	case <-time.After(5 * time.Second):
		t.Fatal("the unreachable process was not stopped")
	}
	if err := host.Management.Teardown.TeardownAll(t.Context(), 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}

func TestProcessExitDropsEndpoint(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.editor")
	putEndpoint(host.Management, "p", transport.Endpoint{Host: "127.0.0.1", Port: 4321, Token: "old"})

	plugin.GetSupervisors(host.Management.Registry).Drop("p")
	_, stillThere := plugin.GetSupervisors(host.Management.Registry).GetEndpoint("p")
	if stillThere {
		t.Fatal("the endpoint of a stopped plugin was kept")
	}
}

func TestEnsureActive_PreservesPluginInUseDuringConcurrentEviction(t *testing.T) {
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)
	clock := testsupport.NewClock()
	host := newDiscoveredHostAt(t, clock, tmp)
	var started atomic.Int32
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, nil))
	var evictions atomic.Int32
	stop := make(chan struct{})
	var evictor sync.WaitGroup
	evictor.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				evictions.Add(checkedint.ClampInt32(len(host.Management.Teardown.EvictIdle(t.Context(), 0, 20*time.Millisecond))))
			}
		}
	})
	var stopOnce sync.Once
	stopEvictor := func() {
		stopOnce.Do(func() { close(stop) })
		evictor.Wait()
	}
	t.Cleanup(stopEvictor)

	for i := 0; i < 60 || (evictions.Load() == 0 && i < 5000); i++ {
		endpoint, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder())
		if err != nil {
			t.Fatalf("round %d: EnsureActive failed: %v", i, err)
		}
		if supervision.IsNoEndpoint(endpoint) {
			t.Fatalf("round %d: EnsureActive returned an empty endpoint", i)
		}
		sup := supervisorOf(host.Management, "org.example.sample")
		if state := sup.GetState(); state != lifecycle.StateActive {
			t.Fatalf("round %d: a held plugin is in state %v", i, state)
		}
		host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
		clock.Advance(1050 * time.Millisecond)
	}
	stopEvictor()
	if evictions.Load() == 0 {
		t.Fatal("the evictor never stopped an idle plugin, so the race was not exercised")
	}
	if err := host.Management.Teardown.TeardownAll(t.Context(), 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}

func TestCloseStdin_PreservesNewerProcessStdin(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.editor")
	oldPipe, newPipe := &testCloser{}, &testCloser{}
	host.Supervision.Processes.HoldStdin("p", 1, oldPipe)
	host.Supervision.Processes.HoldStdin("p", 2, newPipe)

	host.Supervision.Processes.CloseStdin("p", 1)

	if !oldPipe.getIsClosed() {
		t.Fatal("expected the evicted process stdin to be closed")
	}
	if newPipe.getIsClosed() {
		t.Fatal("closed the stdin of a newer process")
	}
	if err := host.Management.Teardown.TeardownAll(t.Context(), 10*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}

func TestEnsureActiveWaitsForAPluginThatIsBeingDeactivated(t *testing.T) {
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)
	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)
	var started atomic.Int32
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, nil))
	first, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder())
	if err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}
	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
	sup := supervisorOf(host.Management, "org.example.sample")
	dropEndpoint(host.Management, "org.example.sample")
	if !sup.BeginDeactivation(0, testsupport.GetMachine().Now()) {
		t.Fatal("expected the idle plugin to begin deactivating")
	}

	type result struct {
		endpoint transport.Endpoint
		err      error
	}
	reply := make(chan result, 1)
	go func() {
		endpoint, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder())
		reply <- result{endpoint: endpoint, err: err}
	}()

	select {
	case got := <-reply:
		t.Fatalf("EnsureActive answered while the plugin was deactivating: %+v", got)
	case <-time.After(50 * time.Millisecond):
	}

	if err := sup.Teardown(t.Context(), 50*time.Millisecond, nil); err != nil {
		t.Fatalf("Teardown failed: %v", err)
	}
	got := <-reply
	if got.err != nil {
		t.Fatalf("EnsureActive failed: %v", got.err)
	}
	if supervision.IsNoEndpoint(got.endpoint) || got.endpoint.Token == first.Token {
		t.Fatalf("expected a fresh endpoint from a new process, got %+v", got.endpoint)
	}
	if started.Load() != 2 {
		t.Fatalf("expected the plugin to be launched twice, got %d", started.Load())
	}
	if err := host.Management.Teardown.TeardownAll(t.Context(), 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}
