package plugin_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
)

const (
	stderrLinesHook   = ".stderr-lines"
	childFileHook     = ".child-file"
	childRoleVariable = "NUMEN_TEST_CHILD_ROLE"
)

func readHook(suffix string) (string, bool) {
	self, err := os.Executable()
	if err != nil {
		return "", false
	}
	text, err := os.ReadFile(self + suffix)
	return string(text), err == nil
}

func writeHook(t *testing.T, binary, suffix, text string) {
	t.Helper()
	if err := os.WriteFile(binary+suffix, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestMain makes the test binary a plugin when a stderrLinesHook file lies beside it: it writes the
// text to stderr and exits without a ready line. With a childFileHook file it is a plugin that starts a child
// process, which writes its pid and the port it listens on to that file, and serves Ping until it is killed.
func TestMain(m *testing.M) {
	if file, isChild := os.LookupEnv(childRoleVariable); isChild {
		os.Exit(runListeningChild(file))
	}
	if file, isPlugin := readHook(childFileHook); isPlugin {
		os.Exit(runPluginWithAChild(file))
	}
	if lines, isPlugin := readHook(stderrLinesHook); isPlugin {
		if _, err := fmt.Fprint(os.Stderr, lines); err != nil {
			os.Exit(2)
		}
		// Close stderr before os.Exit; coverage exit hooks run inside os.Exit and write to os.Stderr.
		if err := os.Stderr.Close(); err != nil {
			os.Exit(2)
		}
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func runPluginWithAChild(file string) int {
	time.AfterFunc(time.Minute, func() { os.Exit(0) })
	ctx := context.Background()
	self, err := os.Executable()
	if err != nil {
		return 2
	}
	child := exec.CommandContext(ctx, self)
	child.Env = append(os.Environ(), childRoleVariable+"="+file)
	if err := child.Start(); err != nil {
		return 2
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return 2
	}
	if _, err := fmt.Fprintf(os.Stdout, "NUMEN_READY port=%d\n", getPort(listener)); err != nil {
		return 2
	}
	mux := http.NewServeMux()
	wiretest.HandlePluginLifecycle(mux)
	server := &http.Server{Handler: mux, ReadHeaderTimeout: time.Second}
	if err := server.Serve(listener); err != nil {
		return 2
	}
	return 0
}

func runListeningChild(file string) int {
	time.AfterFunc(time.Minute, func() { os.Exit(0) })
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return 2
	}
	line := strconv.Itoa(os.Getpid()) + " " + strconv.Itoa(getPort(listener))
	if err := os.WriteFile(file+".part", []byte(line), 0o600); err != nil {
		return 2
	}
	if err := os.Rename(file+".part", file); err != nil {
		return 2
	}
	// Each connection is accepted and closed, so the queue of the listener never fills and a connection is
	// refused only after the process has ended.
	for {
		conn, err := listener.Accept()
		if err != nil {
			return 2
		}
		if err := conn.Close(); err != nil {
			return 2
		}
	}
}

func getPort(listener net.Listener) int {
	if addr, ok := listener.Addr().(*net.TCPAddr); ok {
		return addr.Port
	}
	return 0
}

// TestHelperProcessIdles is the body of the child process the launcher starts; it does nothing in a normal run.
func TestHelperProcessIdles(t *testing.T) { wiretest.RunIdleChild(t) }
