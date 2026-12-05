package wiretest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	manifestdomain "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"connectrpc.com/connect"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func CreateTestPluginTree(t *testing.T, dir string) {
	t.Helper()
	pDir := filepath.Join(dir, "sample")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}

	manifest := `{
		"id": "org.example.sample",
		"name": "Sample Plugin",
		"version": "1.0.0",
		"description": "Sample",
		"capabilities": ["tools"],
		"targets": ["desktop.editor"],
		"activationEvents": [{"event": "onIndexChanged"}],
		"contributes": {
			"readers": [{"id": "pdf", "contentTypes": ["application/pdf"], "rank": "default"}]
		},
		"permissions": ["vault:read"],
		"backend": {"entrypoint": "bin/sample"},
		"frontend": {},
		"settings": []
	}`
	if err := os.WriteFile(filepath.Join(pDir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatalf("write manifest failed: %v", err)
	}
}

// IsReaped reports whether err is the error of a signal or a wait for a process that has been waited for.
func IsReaped(err error) bool {
	return errors.Is(err, os.ErrProcessDone) || isReleased(err)
}

// HasExited reports whether err is the error of a signal for a process that no longer runs.
func HasExited(err error) bool {
	return IsReaped(err) || isTerminated(err)
}

func KillProcess(t *testing.T, p *os.Process) {
	t.Helper()
	if err := p.Kill(); err != nil && !HasExited(err) {
		t.Errorf("kill process: %v", err)
	}
}

// ReapProcess waits for a killed process to exit. A process that the host has already waited for is not an error.
func ReapProcess(t *testing.T, p *os.Process) {
	t.Helper()
	if _, err := p.Wait(); err != nil && !IsReaped(err) && !errors.Is(err, syscall.ECHILD) {
		t.Errorf("wait for process: %v", err)
	}
}

func WaitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for !condition() {
		select {
		case <-timeout.C:
			t.Fatalf("timed out waiting for %s", what)
		case <-ticker.C:
		}
	}
}

const (
	helperProcessEnv = "NUMEN_WIRE_HELPER_PROCESS"
	idleMode         = "idle"
	readMode         = "read"
)

// NewIdleCommand returns a command that runs a child process doing nothing until it is killed.
func NewIdleCommand(ctx context.Context) *exec.Cmd {
	return newHelperCommand(ctx, idleMode)
}

func newHelperCommand(ctx context.Context, mode string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperProcessIdles$")
	cmd.Env = append(os.Environ(), helperProcessEnv+"="+mode)
	return cmd
}

// RunIdleChild is the body of the child process NewIdleCommand and StartSleepProcess start, called from a test
// named TestHelperProcessIdles in each package that starts one. The child of NewIdleCommand idles for a minute,
// the child of StartSleepProcess until its standard input closes. It does nothing in a normal run.
func RunIdleChild(t *testing.T) {
	t.Helper()
	switch os.Getenv(helperProcessEnv) {
	case idleMode:
		time.Sleep(time.Minute)
	case readMode:
		if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
			t.Error(err)
		}
	}
}

// protocolLifecycle answers Ping with the protocol it holds.
type protocolLifecycle struct {
	numenv1connect.UnimplementedPluginLifecycleServiceHandler
	protocol int32
}

func (p protocolLifecycle) Ping(
	_ context.Context,
	_ *connect.Request[v1.PingRequest],
) (*connect.Response[v1.PingResponse], error) {
	return connect.NewResponse(&v1.PingResponse{Protocol: p.protocol}), nil
}

// ServePing starts a server answering Ping with the given protocol and returns its port.
func ServePing(t *testing.T, protocol int32) int {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewPluginLifecycleServiceHandler(protocolLifecycle{protocol: protocol}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	addr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("expected *net.TCPAddr, got %T", srv.Listener.Addr())
	}
	return addr.Port
}

// ServeHostPing starts a server answering Ping with the host's protocol and returns its port.
func ServeHostPing(t *testing.T) int {
	t.Helper()
	return ServePing(t, manifestdomain.ProtocolVersion)
}

func GetPort(tb testing.TB, server *httptest.Server) int {
	tb.Helper()
	addr, ok := server.Listener.Addr().(*net.TCPAddr)
	if !ok {
		tb.Fatalf("test server listens on %T, want a TCP address", server.Listener.Addr())
	}
	return addr.Port
}

// StartSleepProcess starts a placeholder for a plugin's process, which runs until its standard input closes,
// and kills and reaps it when the test ends.
func StartSleepProcess(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := newHelperCommand(t.Context(), readMode)
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("open the input of the mock proc: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start mock proc failed: %v", err)
	}
	t.Cleanup(func() {
		KillProcess(t, cmd.Process)
		ReapProcess(t, cmd.Process)
		if err := input.Close(); err != nil {
			t.Error(err)
		}
	})
	return cmd
}

// GetReadyOutput returns the stdout of a plugin that reports it listens on port.
func GetReadyOutput(port int) io.ReadCloser {
	return io.NopCloser(strings.NewReader(fmt.Sprintf("NUMEN_READY port=%d\n", port)))
}
