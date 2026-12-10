package plugin_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"github.com/jiva-studio/numen/libs/shared/protocol"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/process"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func getTestHolder() plugindomain.Holder {
	return plugindomain.Holder{Who: plugindomain.WhoWindow, Why: "open view"}
}

func newDiscoveredHostAt(t *testing.T, clock container.PluginClock, root string) *pluginhost.Host {
	t.Helper()
	host := pluginhost.New(clock, "desktop.editor", root)
	if err := host.Management.Discovery.Discover(); err != nil {
		t.Fatalf("Discover failed: %v", err)
	}
	return host
}

func launchProcess(cmd *exec.Cmd, fallback int) supervision.Launcher {
	return func(_ context.Context, _ manifest.DiscoveredPlugin, port int, _ string) (*os.Process, io.ReadCloser, error) {
		if port == 0 {
			port = fallback
		}
		return cmd.Process, wiretest.GetReadyOutput(port), nil
	}
}

func launchProcessAt(cmd *exec.Cmd, port int) supervision.Launcher {
	return func(context.Context, manifest.DiscoveredPlugin, int, string) (*os.Process, io.ReadCloser, error) {
		return cmd.Process, wiretest.GetReadyOutput(port), nil
	}
}

func serveLifecycle(t *testing.T, handler numenv1connect.PluginLifecycleServiceHandler) int {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewPluginLifecycleServiceHandler(handler))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return wiretest.GetPort(t, srv)
}

func createNamedTestPlugin(t *testing.T, dir, id string) {
	t.Helper()
	pDir := filepath.Join(dir, id)
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}

	manifest := fmt.Sprintf(`{
		"id": %q,
		"name": %q,
		"version": "1.0.0",
		"description": "test plugin",
		"capabilities": ["tools"],
		"targets": ["desktop.editor"],
		"permissions": ["vault:read"],
		"services": ["%[1]s.TestService"], "backend": {"entrypoint": "bin/test"},
		"frontend": {},
		"settings": []
	}`, id, id)
	if err := os.WriteFile(filepath.Join(pDir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatalf("write manifest failed: %v", err)
	}
}

func TestHostDiscoveryAndLookup(t *testing.T) {
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)

	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)

	plugins := host.Management.Registry.ListPlugins()
	if len(plugins) != 1 {
		t.Fatalf("expected 1 plugin, got %d", len(plugins))
	}

	p, ok := host.Management.Registry.GetPlugin("org.example.sample")
	if !ok || p.Manifest.ID != "org.example.sample" {
		t.Fatal("expected to find org.example.sample")
	}

	capPlugin, ok := host.Management.Registry.FindPluginByCapability("tools")
	if !ok || capPlugin.Manifest.ID != "org.example.sample" {
		t.Fatal("expected to find plugin by capability tools")
	}
}

func TestHostLifecycleWithMockLauncher(t *testing.T) {
	tmp := t.TempDir()
	pingPort := wiretest.ServeHostPing(t)
	wiretest.CreateTestPluginTree(t, tmp)

	host := pluginhost.New(testsupport.GetMachine(), "desktop.editor", tmp)
	host.Management.ContentTypes.SetContentTypeTable(contenttype.Open())
	if err := host.Management.Discovery.Discover(); err != nil {
		t.Fatalf("Discover failed: %v", err)
	}

	cmd := wiretest.StartSleepProcess(t)

	host.Supervision.Processes.SetLauncher(launchProcess(cmd, pingPort))

	ctx := t.Context()
	endpoint, err := host.Management.Activation.EnsureActive(ctx, "org.example.sample", getTestHolder())
	if err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}
	if endpoint.Port == 0 || endpoint.Token == "" {
		t.Fatalf("expected non-zero port and token, got %+v", endpoint)
	}

	// Calling EnsureActive again should return the existing active endpoint
	endpoint2, err := host.Management.Activation.EnsureActive(ctx, "org.example.sample", getTestHolder())
	if err != nil {
		t.Fatalf("second EnsureActive failed: %v", err)
	}
	if endpoint.Port != endpoint2.Port || endpoint.Token != endpoint2.Token {
		t.Fatalf("expected identical endpoints, got %+v and %+v", endpoint, endpoint2)
	}

	// Release twice to enter idle state
	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())

	// TriggerEvent for matching event
	activated, err := host.Management.Events.TriggerEvent(ctx, protocol.GetIndexChangedEvent("v-1"))
	if err != nil {
		t.Fatalf("TriggerEvent failed: %v", err)
	}
	if len(activated) != 1 || activated[0] != "org.example.sample" {
		t.Fatalf("expected org.example.sample to be activated, got %v", activated)
	}

	// EvictIdle test
	evicted := host.Management.Teardown.EvictIdle(ctx, 10*time.Millisecond, 50*time.Millisecond)
	// The plugin holds a lease, so it is not evicted
	if len(evicted) != 0 {
		t.Fatalf("expected 0 evicted before threshold, got %v", evicted)
	}

	// Cleanup
	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
	if err := host.Management.Teardown.TeardownAll(ctx, 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}

func TestHostEvictLoopTeardown(t *testing.T) {
	management, _ := container.NewPluginRoles(testsupport.GetMachine(), "desktop.editor")
	if !management.Teardown.IsEvicting() {
		t.Fatal("expected evict loop to be running")
	}

	ctx := t.Context()
	if err := management.Teardown.TeardownAll(ctx, 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}

	if management.Teardown.IsEvicting() {
		t.Fatal("expected evict loop to be stopped after TeardownAll")
	}

	if err := management.Teardown.TeardownAll(ctx, 50*time.Millisecond); err != nil {
		t.Fatalf("second TeardownAll failed: %v", err)
	}
}

func TestIsWhitelistedEnv(t *testing.T) {
	allowed := []string{
		"PATH", "path", "Path",
		"HOME", "home",
		"USER", "user",
		"TMP", "tmp",
		"TEMP", "temp",
		"SYSTEMROOT", "SystemRoot",
		"SYSTEMDRIVE", "SystemDrive",
		"APPDATA", "AppData",
		"LOCALAPPDATA", "LocalAppData",
		"LANG", "lang",
		"LC_ALL", "lc_ctype", "LC_MESSAGES",
	}
	for _, k := range allowed {
		if !process.IsWhitelistedEnv(k) {
			t.Errorf("expected %s to be allowed in environment whitelist", k)
		}
	}

	disallowed := []string{
		"AWS_SECRET_ACCESS_KEY",
		"GITHUB_TOKEN",
		"PRIVATE_KEY",
		"DATABASE_URL",
		"SECRET",
		"MY_VAR",
		"FOO",
	}
	for _, k := range disallowed {
		if process.IsWhitelistedEnv(k) {
			t.Errorf("expected %s to be blocked from environment whitelist", k)
		}
	}
}

func TestHostEmitEventActivation(t *testing.T) {
	tmp := t.TempDir()
	pingPort := wiretest.ServeHostPing(t)
	wiretest.CreateTestPluginTree(t, tmp)

	host := pluginhost.New(testsupport.GetMachine(), "desktop.editor", tmp)
	host.Management.ContentTypes.SetContentTypeTable(contenttype.Open())
	if err := host.Management.Discovery.Discover(); err != nil {
		t.Fatalf("Discover failed: %v", err)
	}

	cmd := wiretest.StartSleepProcess(t)

	host.Supervision.Processes.SetLauncher(launchProcess(cmd, pingPort))

	ctx := t.Context()

	// Initial state is dormant
	sup := supervisorOf(host.Management, "org.example.sample")
	if sup == nil || sup.GetState() != lifecycle.StateDormant {
		t.Fatalf("expected initial state dormant, got %v", sup.GetState())
	}

	// Emit the event through the debounced event bus
	host.Management.Events.EmitEvent(protocol.GetIndexChangedEvent("v-1"))
	if err := host.Management.Events.GetEventBus().Flush(ctx); err != nil {
		t.Fatal(err)
	}

	// Plugin should now be activated
	if sup.GetState() != lifecycle.StateActive && sup.GetState() != lifecycle.StateIdle {
		t.Fatalf("expected state active or idle after EmitEvent, got %v", sup.GetState())
	}

	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
	if err := host.Management.Teardown.TeardownAll(ctx, 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}

func TestHostDrainsStdoutAfterPasseshake(t *testing.T) {
	tmp := t.TempDir()
	pingPort := wiretest.ServeHostPing(t)
	wiretest.CreateTestPluginTree(t, tmp)

	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)

	cmd := wiretest.StartSleepProcess(t)

	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatalf("create pipe failed: %v", err)
	}

	host.Supervision.Processes.SetLauncher(func(_ context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		return cmd.Process, pr, nil
	})

	writeDone := make(chan error, 1)
	go func() {
		defer testsupport.Close(t, pw)
		if _, err := pw.Write([]byte(fmt.Sprintf("NUMEN_READY port=%d\n", pingPort))); err != nil {
			writeDone <- err
			return
		}
		// Write >64KB to overflow the standard OS pipe buffer.
		largePayload := bytes.Repeat([]byte("A"), 128*1024)
		if _, err := pw.Write(largePayload); err != nil {
			writeDone <- err
			return
		}
		writeDone <- nil
	}()

	ctx := t.Context()
	endpoint, err := host.Management.Activation.EnsureActive(ctx, "org.example.sample", getTestHolder())
	if err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}
	if endpoint.Port != pingPort {
		t.Fatalf("expected port %d, got %d", pingPort, endpoint.Port)
	}

	select {
	case err := <-writeDone:
		if err != nil {
			t.Fatalf("write to pipe failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for large stdout write to complete")
	}

	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
	if err := host.Management.Teardown.TeardownAll(ctx, 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}

func TestHostEnsureActiveConcurrentSamePlugin(t *testing.T) {
	tmp := t.TempDir()
	pingPort := wiretest.ServeHostPing(t)
	createNamedTestPlugin(t, tmp, "test.concurrent")

	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)

	cmd := wiretest.StartSleepProcess(t)

	var launchCount atomic.Int32
	launchStarted := make(chan struct{})
	allowHandshake := make(chan struct{})
	var once sync.Once

	host.Supervision.Processes.SetLauncher(func(_ context.Context, _ manifest.DiscoveredPlugin, port int, _ string) (*os.Process, io.ReadCloser, error) {
		launchCount.Add(1)
		once.Do(func() {
			close(launchStarted)
		})
		<-allowHandshake
		actualPort := port
		if actualPort == 0 {
			actualPort = pingPort
		}
		return cmd.Process, wiretest.GetReadyOutput(actualPort), nil
	})

	const numGoroutines = 8
	var wg sync.WaitGroup
	endpoints := make([]transport.Endpoint, numGoroutines)
	errs := make([]error, numGoroutines)

	wg.Go(func() {
		endpoints[0], errs[0] = host.Management.Activation.EnsureActive(t.Context(), "test.concurrent", getTestHolder())
	})

	<-launchStarted

	for i := 1; i < numGoroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			endpoints[idx], errs[idx] = host.Management.Activation.EnsureActive(t.Context(), "test.concurrent", getTestHolder())
		}(i)
	}

	close(allowHandshake)
	wg.Wait()

	for i := range numGoroutines {
		if errs[i] != nil {
			t.Fatalf("goroutine %d returned error: %v", i, errs[i])
		}
		if endpoints[i].Port != pingPort {
			t.Fatalf("goroutine %d port = %d, want %d", i, endpoints[i].Port, pingPort)
		}
		if endpoints[i].Token != endpoints[0].Token {
			t.Fatalf("goroutine %d token mismatch: %s vs %s", i, endpoints[i].Token, endpoints[0].Token)
		}
	}

	if count := launchCount.Load(); count != 1 {
		t.Fatalf("expected 1 process launch, got %d", count)
	}

	for range numGoroutines {
		host.Management.Activation.Release("test.concurrent", endpointOf(host.Management, "test.concurrent").Token, getTestHolder())
	}
	if err := host.Management.Teardown.TeardownAll(t.Context(), 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}

func TestHostEnsureActiveEliminatesHeadOfLineBlocking(t *testing.T) {
	tmp := t.TempDir()
	slowPort := wiretest.ServeHostPing(t)
	fastPort := wiretest.ServeHostPing(t)
	createNamedTestPlugin(t, tmp, "plugin.slow")
	createNamedTestPlugin(t, tmp, "plugin.fast")

	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)

	cmdSlow := wiretest.StartSleepProcess(t)

	cmdFast := wiretest.StartSleepProcess(t)

	slowStarted := make(chan struct{})
	slowAllowHandshake := make(chan struct{})

	host.Supervision.Processes.SetLauncher(func(_ context.Context, p manifest.DiscoveredPlugin, port int, _ string) (*os.Process, io.ReadCloser, error) {
		if p.Manifest.ID == "plugin.slow" {
			close(slowStarted)
			<-slowAllowHandshake
			actualPort := port
			if actualPort == 0 {
				actualPort = slowPort
			}
			return cmdSlow.Process, wiretest.GetReadyOutput(actualPort), nil
		}
		actualPort := port
		if actualPort == 0 {
			actualPort = fastPort
		}
		return cmdFast.Process, wiretest.GetReadyOutput(actualPort), nil
	})

	var slowWg sync.WaitGroup
	var slowEndpoint transport.Endpoint
	var slowErr error

	slowWg.Go(func() {
		slowEndpoint, slowErr = host.Management.Activation.EnsureActive(t.Context(), "plugin.slow", getTestHolder())
	})

	<-slowStarted

	fastEndpoint, err := host.Management.Activation.EnsureActive(t.Context(), "plugin.fast", getTestHolder())
	if err != nil {
		t.Fatalf("EnsureActive on fast plugin failed while slow plugin was handshaking: %v", err)
	}
	if fastEndpoint.Port != fastPort {
		t.Fatalf("fast plugin expected port %d, got %d", fastPort, fastEndpoint.Port)
	}

	plugins := host.Management.Registry.ListPlugins()
	if len(plugins) != 2 {
		t.Fatalf("expected 2 plugins, got %d", len(plugins))
	}
	status, ok := host.Management.Registry.GetPluginStatus("plugin.fast")
	if !ok || !status.IsActive {
		t.Fatalf("expected plugin.fast to be active, got ok=%v, active=%v", ok, status.IsActive)
	}

	close(slowAllowHandshake)
	slowWg.Wait()

	if slowErr != nil {
		t.Fatalf("slow plugin EnsureActive failed: %v", slowErr)
	}
	if slowEndpoint.Port != slowPort {
		t.Fatalf("slow plugin expected port %d, got %d", slowPort, slowEndpoint.Port)
	}

	host.Management.Activation.Release("plugin.slow", endpointOf(host.Management, "plugin.slow").Token, getTestHolder())
	host.Management.Activation.Release("plugin.fast", endpointOf(host.Management, "plugin.fast").Token, getTestHolder())
	if err := host.Management.Teardown.TeardownAll(t.Context(), 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}

func TestHostEnsureActiveConcurrentFailure(t *testing.T) {
	tmp := t.TempDir()
	createNamedTestPlugin(t, tmp, "test.fail")

	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)

	launchStarted := make(chan struct{})
	allowFailure := make(chan struct{})
	var once sync.Once
	failErr := errors.New("simulated launch failure")

	host.Supervision.Processes.SetLauncher(func(_ context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		once.Do(func() {
			close(launchStarted)
		})
		<-allowFailure
		return nil, nil, failErr
	})

	const numGoroutines = 4
	var wg sync.WaitGroup
	errs := make([]error, numGoroutines)

	wg.Go(func() {
		_, errs[0] = host.Management.Activation.EnsureActive(t.Context(), "test.fail", getTestHolder())
	})

	<-launchStarted

	for i := 1; i < numGoroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = host.Management.Activation.EnsureActive(t.Context(), "test.fail", getTestHolder())
		}(i)
	}

	close(allowFailure)
	wg.Wait()

	for i := range numGoroutines {
		if errs[i] == nil {
			t.Fatalf("goroutine %d expected error, got nil", i)
		}
	}

	status, ok := host.Management.Registry.GetPluginStatus("test.fail")
	if !ok {
		t.Fatal("expected status for test.fail")
	}
	if status.IsActive {
		t.Fatal("expected plugin to be inactive after failure")
	}
}

func TestHostEnsureActiveContextCanceledWhileActivating(t *testing.T) {
	tmp := t.TempDir()
	pingPort := wiretest.ServeHostPing(t)
	createNamedTestPlugin(t, tmp, "test.cancel")

	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)

	cmd := wiretest.StartSleepProcess(t)

	launchStarted := make(chan struct{})
	allowHandshake := make(chan struct{})

	host.Supervision.Processes.SetLauncher(func(_ context.Context, _ manifest.DiscoveredPlugin, port int, _ string) (*os.Process, io.ReadCloser, error) {
		close(launchStarted)
		<-allowHandshake
		actualPort := port
		if actualPort == 0 {
			actualPort = pingPort
		}
		return cmd.Process, wiretest.GetReadyOutput(actualPort), nil
	})

	var wg sync.WaitGroup
	var activeEp transport.Endpoint
	var activeErr error

	wg.Go(func() {
		activeEp, activeErr = host.Management.Activation.EnsureActive(t.Context(), "test.cancel", getTestHolder())
	})

	<-launchStarted

	cancelCtx, cancel := context.WithCancel(t.Context())
	cancelErrCh := make(chan error, 1)
	go func() {
		_, err := host.Management.Activation.EnsureActive(cancelCtx, "test.cancel", getTestHolder())
		cancelErrCh <- err
	}()

	cancel()

	select {
	case err := <-cancelErrCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for canceled EnsureActive call")
	}

	close(allowHandshake)
	wg.Wait()

	if activeErr != nil {
		t.Fatalf("primary activation failed: %v", activeErr)
	}
	if activeEp.Port != pingPort {
		t.Fatalf("expected port %d, got %d", pingPort, activeEp.Port)
	}

	host.Management.Activation.Release("test.cancel", endpointOf(host.Management, "test.cancel").Token, getTestHolder())
	if err := host.Management.Teardown.TeardownAll(t.Context(), 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}
