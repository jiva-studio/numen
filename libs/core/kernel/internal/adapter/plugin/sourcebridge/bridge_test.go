package sourcebridge_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/plugintest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type stubSource struct {
	numenv1connect.UnimplementedSearchSourceServiceHandler
}

func (stubSource) DescribeSearchSource(
	context.Context, *connect.Request[v1.DescribeSearchSourceRequest],
) (*connect.Response[v1.DescribeSearchSourceResponse], error) {
	return connect.NewResponse(&v1.DescribeSearchSourceResponse{}), nil
}

func newLeaseHost(t *testing.T) *plugintest.LeaseHost {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewSearchSourceServiceHandler(stubSource{}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return &plugintest.LeaseHost{Endpoint: transport.Endpoint{Host: "127.0.0.1", Port: wiretest.GetPort(t, server)}}
}

func indexText(ctx context.Context, bridge *sourcebridge.Source) ([][]float32, error) {
	return bridge.IndexTexts(ctx, searchsource.Place{}, []searchsource.Text{{ChunkID: "1", Text: "a"}})
}

func TestOpenWithoutASourceReturnsNotInstalled(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	roles := pluginhost.Join(host)

	bridge, err := sourcebridge.Open(t.Context(), roles, roles, nil, testsupport.GetMachine())

	var unavailable *plugin.UnavailableError
	if !errors.As(err, &unavailable) || unavailable.Reason != plugin.NotInstalled || !errors.Is(err, domain.ErrUnavailable) {
		t.Errorf("Open = %v, want a plugin that is not installed", err)
	}
	if bridge != nil {
		t.Errorf("a bridge was returned with the error: %v", bridge)
	}
}

func TestOpenOfASourceThatFailsToStartReturnsUnavailable(t *testing.T) {
	host := newLeaseHost(t)
	host.EnsureErr = errors.New("the plugin is down")

	bridge, err := sourcebridge.Open(t.Context(), host, host, nil, testsupport.GetMachine())

	if !errors.Is(err, domain.ErrUnavailable) || bridge != nil {
		t.Errorf("Open = %v, %v, want no bridge and domain.ErrUnavailable", bridge, err)
	}
	if acquired, released := host.Acquired.Load(), host.Released.Load(); acquired != released {
		t.Errorf("acquired %d references, released %d", acquired, released)
	}
}

func TestTheBridgeReleasesTheSourceAfterAFailedCall(t *testing.T) {
	host := newLeaseHost(t)
	bridge, err := sourcebridge.Open(t.Context(), host, host, nil, testsupport.GetMachine())
	if err != nil {
		t.Fatal(err)
	}
	opened := host.Acquired.Load()

	if vectors, err := indexText(t.Context(), bridge); err == nil || vectors != nil {
		t.Fatalf("IndexTexts of a source without that call = %v, %v, want an error and no vectors", vectors, err)
	}
	if acquired, released := host.Acquired.Load(), host.Released.Load(); acquired <= opened || acquired != released {
		t.Errorf("after the call %d references are acquired and %d released, want one more than the %d of the opening, all released", acquired, released, opened)
	}
	for range 2 {
		if err := bridge.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if acquired, released := host.Acquired.Load(), host.Released.Load(); acquired != released {
		t.Errorf("after two closes %d references are acquired and %d released", acquired, released)
	}
}

// restartingLauncher starts a process and a source on a port of its own at each launch.
type restartingLauncher struct {
	t       *testing.T
	mu      sync.Mutex
	procs   []*os.Process
	sources []*mockSourceServer
	servers []*httptest.Server
}

func (l *restartingLauncher) launch(ctx context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
	cmd := wiretest.NewIdleCommand(context.WithoutCancel(ctx))
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	l.t.Cleanup(func() { wiretest.KillProcess(l.t, cmd.Process) })
	source := &mockSourceServer{}
	mux := http.NewServeMux()
	wiretest.HandlePluginLifecycle(mux)
	mux.Handle(numenv1connect.NewSearchSourceServiceHandler(source))
	server := httptest.NewServer(mux)
	l.t.Cleanup(server.Close)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.procs, l.sources, l.servers = append(l.procs, cmd.Process), append(l.sources, source), append(l.servers, server)
	return cmd.Process, wiretest.GetReadyOutput(wiretest.GetPort(l.t, server)), nil
}

func (l *restartingLauncher) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.procs)
}

func (l *restartingLauncher) stop(pos int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	wiretest.KillProcess(l.t, l.procs[pos])
	l.servers[pos].Close()
}

func (l *restartingLauncher) listRequests(pos int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	source := l.sources[pos]
	source.mu.Lock()
	defer source.mu.Unlock()
	return slices.Clone(source.asked)
}

func TestTheBridgeReachesASourceStartedAgainOnAnotherPort(t *testing.T) {
	host := startSource(t, &mockSourceServer{})
	launcher := &restartingLauncher{t: t}
	host.Supervision.Processes.SetLauncher(launcher.launch)
	roles := pluginhost.Join(host)
	bridge, err := sourcebridge.Open(t.Context(), roles, roles, nil, testsupport.GetMachine())
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer testsupport.Close(t, bridge)
	if _, err := indexText(t.Context(), bridge); err != nil {
		t.Fatalf("the first call failed: %v", err)
	}

	// The process started for the description may have stopped, so the call may have started a second one.
	started := launcher.count()
	launcher.stop(started - 1)
	wiretest.WaitUntil(t, "the stopped plugin to lose its endpoint", func() bool {
		return !host.Management.Activation.HasEndpoint("md.numen.embeddings")
	})

	if _, err := indexText(t.Context(), bridge); err != nil {
		t.Fatalf("the call after the restart failed: %v", err)
	}
	if got := launcher.count(); got != started+1 {
		t.Fatalf("the plugin was started %d times, want %d", got, started+1)
	}
	if got := launcher.listRequests(started); !slices.Equal(got, []string{"index"}) {
		t.Errorf("the source started again received %v, want one index request", got)
	}
}
