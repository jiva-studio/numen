package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"github.com/jiva-studio/numen/plugins/tools-updater/backend/api"
)

func startTestCore(t *testing.T) *linkedCore {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, dir)
	}
	var errOut bytes.Buffer
	core, err := startCore(dir, &errOut)
	if err != nil {
		t.Fatalf("startCore: %v\n%s", err, errOut.String())
	}
	t.Cleanup(func() {
		if err := core.Close(); err != nil {
			t.Error(err)
		}
	})
	return core
}

func getUpdateStatus(t *testing.T, core *linkedCore) api.Status {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, core.url+"/"+api.Service+"/"+api.MethodGetStatus, bytes.NewReader([]byte("{}")))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+core.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
	})
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("the plugin answered %s: %s", res.Status, body)
	}
	var status api.Status
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatal(err)
	}
	return status
}

// A plugin linked into the binary answers a window on the route a plugin process would answer on.
func TestLinkedPluginAnswersOnTheRouteOfTheWindow(t *testing.T) {
	core := startTestCore(t)

	if status := getUpdateStatus(t, core); status.State != api.StateUnchecked || status.Update != nil {
		t.Errorf("the plugin answered %+v, want an unchecked state", status)
	}
}

// The process list the window reads reports the plugin that answered as running in the process of the core.
func TestLinkedPluginIsListedAsRunningInProcess(t *testing.T) {
	core := startTestCore(t)
	getUpdateStatus(t, core)

	client := numenv1connect.NewPluginProcessServiceClient(http.DefaultClient, core.url)
	req := connect.NewRequest(&v1.WatchPluginProcessesRequest{})
	req.Header().Set("Authorization", "Bearer "+core.token)
	stream, err := client.WatchPluginProcesses(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stream.Close(); err != nil {
			t.Error(err)
		}
	})
	if !stream.Receive() {
		t.Fatalf("no list of the plugins that run: %v", stream.Err())
	}
	processes := stream.Msg().GetProcesses()
	if len(processes) != 1 || !processes[0].GetIsInProcess() {
		t.Errorf("the plugins that run are %v, want the linked plugin in process", processes)
	}
}

func TestStartCoreConfiguresReadHeaderTimeoutAndStopsServerOnClose(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, dir)
	}
	var errOut bytes.Buffer
	core, err := startCore(dir, &errOut)
	if err != nil {
		t.Fatalf("startCore: %v\n%s", err, errOut.String())
	}
	if core.server.ReadHeaderTimeout != 10*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 10s", core.server.ReadHeaderTimeout)
	}
	ctx, cancel := context.WithCancel(t.Context())
	origStop := core.stop
	core.stop = func() {
		cancel()
		origStop()
	}

	if err := core.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if strings.Contains(errOut.String(), "numen-linked:") {
		t.Errorf("unexpected error output on clean Close: %q", errOut.String())
	}
	if ctx.Err() == nil {
		t.Error("Close did not invoke stop()")
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, core.url+"/"+api.Service+"/"+api.MethodGetStatus, bytes.NewReader([]byte("{}")))
	if err != nil {
		t.Fatal(err)
	}
	if res, err := http.DefaultClient.Do(req); err == nil {
		if closeErr := res.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Error("HTTP request succeeded after Close(), want connection refused")
	}
}

func TestStartCoreReturnsErrorOnInvalidFilesystemPaths(t *testing.T) {
	t.Run("vault path is a regular file", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "vault"), []byte("block"), 0o600); err != nil {
			t.Fatal(err)
		}
		var errOut bytes.Buffer
		core, err := startCore(dir, &errOut)
		if err == nil {
			if closeErr := core.Close(); closeErr != nil {
				t.Error(closeErr)
			}
			t.Fatal("startCore succeeded when vault path is a file, want error")
		}
		var failed *fs.PathError
		if !errors.As(err, &failed) || failed.Op != "mkdir" || failed.Path != filepath.Join(dir, "vault") {
			t.Errorf("startCore() = %v, want the error of making the vault folder", err)
		}
		if core != nil {
			t.Errorf("core = %v, want nil on error", core)
		}
	})

	t.Run("index path is a directory", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "index.db"), 0o700); err != nil {
			t.Fatal(err)
		}
		var errOut bytes.Buffer
		core, err := startCore(dir, &errOut)
		if err == nil {
			if closeErr := core.Close(); closeErr != nil {
				t.Error(closeErr)
			}
			t.Fatal("startCore succeeded when index.db is a directory, want error")
		}
		if core != nil {
			t.Errorf("core = %v, want nil on error", core)
		}
	})

	t.Run("registry path is a directory", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "vaults.json"), 0o700); err != nil {
			t.Fatal(err)
		}
		var errOut bytes.Buffer
		core, err := startCore(dir, &errOut)
		if err == nil {
			if closeErr := core.Close(); closeErr != nil {
				t.Error(closeErr)
			}
			t.Fatal("startCore succeeded when vaults.json is a directory, want error")
		}
		if core != nil {
			t.Errorf("core = %v, want nil on error", core)
		}
	})
}

func TestStartCoreReportsAThemesFolderItCannotMakeOnItsErrorStream(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, dir)
	}
	if err := os.WriteFile(filepath.Join(dir, "themes"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	core, err := startCore(dir, &errOut)
	if err != nil {
		t.Fatalf("startCore: %v\n%s", err, errOut.String())
	}
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "numen-linked: mkdir "+filepath.Join(dir, "themes")) {
		t.Errorf("error stream = %q, want the themes folder reported by numen-linked", errOut.String())
	}
}

// refusingListener is a listener whose close fails, once the server using it is accepting on it.
type refusingListener struct {
	net.Listener
	err      error
	accepted chan struct{}
	once     *sync.Once
}

func (l refusingListener) Accept() (net.Conn, error) {
	l.once.Do(func() { close(l.accepted) })
	return l.Listener.Accept()
}

func (l refusingListener) Close() error {
	return errors.Join(l.err, l.Listener.Close())
}

func TestCloseAnswersTheErrorOfAServerThatWillNotClose(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, dir)
	}
	var errOut bytes.Buffer
	core, err := startCore(dir, &errOut)
	if err != nil {
		t.Fatalf("startCore: %v\n%s", err, errOut.String())
	}
	var listenConfig net.ListenConfig
	inner, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closeErr := errors.New("the listener will not close")
	accepted := make(chan struct{})
	stubborn := &http.Server{ReadHeaderTimeout: time.Minute}
	go func() {
		if err := stubborn.Serve(refusingListener{inner, closeErr, accepted, &sync.Once{}}); !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	}()
	<-accepted
	if err := core.server.Close(); err != nil {
		t.Fatal(err)
	}
	// The serve of the core reads its server, so the server that will not close goes in a copy of the core.
	stuck := &linkedCore{url: core.url, token: core.token, watch: core.watch, stop: core.stop, opened: core.opened, server: stubborn}

	if err := stuck.Close(); !errors.Is(err, closeErr) {
		t.Errorf("Close() = %v, want the error of closing the server", err)
	}
}
