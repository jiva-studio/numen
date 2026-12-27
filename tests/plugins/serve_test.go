// Package plugins runs plugins in the real core: each test starts `numen serve` on a temporary vault and calls a
// plugin the way its users do. `make tests_plugins` builds the binaries the tests start.
package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	// closedAddress is a port of this machine nothing listens on.
	closedAddress = "http://127.0.0.1:9"
	startLimit    = 30 * time.Second
	stopLimit     = 10 * time.Second
	pollInterval  = 20 * time.Millisecond
)

// core is a running `numen serve` on a new vault, indexed. Only the plugins the test names are enabled, and each plugin
// setting whose default is an address holds closedAddress. Its settings, index and caches are in a folder of the test.
type core struct {
	vault         string
	state         string
	client        *http.Client
	createCommand func(ctx context.Context, args ...string) *exec.Cmd
	stop          func()
}

type pluginManifest struct {
	ID       string `json:"id"`
	Settings []struct {
		Key     string `json:"key"`
		Default any    `json:"default"`
	} `json:"settings"`
}

type vaultState struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	Scan struct {
		IsReady bool   `json:"isReady"`
		Error   string `json:"error"`
	} `json:"scan"`
}

func startCore(t *testing.T, notes map[string]string, settings map[string]map[string]any) *core {
	t.Helper()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	c := &core{vault: createVault(t, "garden", notes), state: state}
	writeSettings(t, repo, filepath.Join(state, "numen.json"), settings)

	socket := filepath.Join(state, "serve.sock")
	c.client = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", socket)
		},
	}}
	t.Cleanup(c.client.CloseIdleConnections)

	c.createCommand = func(ctx context.Context, args ...string) *exec.Cmd {
		locations := []string{
			"--registry", filepath.Join(state, "vaults.json"), "--index", filepath.Join(state, "index.db"), "--socket", socket,
		}
		cmd := exec.CommandContext(ctx, filepath.Join(repo, "tests/plugins/bin/numen"), append(locations, args...)...)
		cmd.Env = createEnvironment(repo, state)
		return cmd
	}
	if out, err := c.createCommand(t.Context(), "vault", "add", c.vault, "--name", "garden").CombinedOutput(); err != nil {
		t.Fatalf("numen vault add: %v\n%s", err, out)
	}

	c.serve(t)
	return c
}

func (c *core) serve(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	serve := c.createCommand(ctx, "serve", "garden")
	var output bytes.Buffer
	serve.Stdout, serve.Stderr = &output, &output
	serve.Cancel = func() error { return serve.Process.Signal(syscall.SIGTERM) }
	serve.WaitDelay = stopLimit
	if err := serve.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- serve.Wait() }()
	c.stop = sync.OnceFunc(func() {
		cancel()
		if err := <-exited; !errors.Is(err, context.Canceled) {
			t.Errorf("numen serve did not end cleanly: %v", err)
		}
		if t.Failed() {
			t.Logf("numen serve:\n%s", output.String())
			logFiles(t, c.state)
		}
	})
	t.Cleanup(c.stop)

	c.waitUntilIndexed(t, exited)
}

func (c *core) restart(t *testing.T) {
	t.Helper()
	c.stop()
	c.client.CloseIdleConnections()
	c.serve(t)
}

func (c *core) waitUntilIndexed(t *testing.T, exited chan error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), startLimit)
	defer cancel()
	poll := time.NewTicker(pollInterval)
	defer poll.Stop()
	for {
		var state vaultState
		err := c.call(ctx, "numen.v1.VaultService/GetVaultState", struct{}{}, &state)
		if err == nil && state.Scan.Error != "" {
			t.Fatalf("the vault was not indexed: %s", state.Scan.Error)
		}
		if err == nil && state.Scan.IsReady {
			return
		}
		select {
		case end := <-exited:
			exited <- end
			t.Fatalf("numen serve ended before the vault was indexed: %v", end)
		case <-ctx.Done():
			t.Fatalf("the vault was not indexed in %s: %v", startLimit, err)
		case <-poll.C:
		}
	}
}

func (c *core) getVaultState(t *testing.T) vaultState {
	t.Helper()
	var state vaultState
	if err := c.call(t.Context(), "numen.v1.VaultService/GetVaultState", struct{}{}, &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func (c *core) call(ctx context.Context, method string, message, answer any) error {
	raw, err := json.Marshal(message)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://numen/"+method, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.client.Do(request)
	if err != nil {
		return err
	}
	body, err := io.ReadAll(response.Body)
	if err := errors.Join(err, response.Body.Close()); err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return errors.New(method + ": " + response.Status + ": " + string(body))
	}
	return json.Unmarshal(body, answer)
}

func createVault(t *testing.T, name string, notes map[string]string) string {
	t.Helper()
	vault := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(vault, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range notes {
		if err := os.WriteFile(filepath.Join(vault, path), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return vault
}

func writeSettings(t *testing.T, repo, path string, enabled map[string]map[string]any) {
	t.Helper()
	manifests, err := filepath.Glob(filepath.Join(repo, "plugins/*/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	written := map[string]any{
		"v":   1,
		"app": map[string]any{"keys": map[string]any{"credentialsFile": "plaintext"}},
	}
	found := 0
	for _, file := range manifests {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var manifest pluginManifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		folder := filepath.Dir(file)
		values, isEnabled := enabled[filepath.Base(folder)]
		plugin := map[string]any{"enabled": isEnabled}
		for _, setting := range manifest.Settings {
			if address, isText := setting.Default.(string); isText && strings.Contains(address, "://") {
				plugin[setting.Key] = closedAddress
			}
		}
		if isEnabled {
			found++
			if _, err := os.Stat(filepath.Join(folder, "bin", filepath.Base(folder))); err != nil {
				t.Fatalf("the plugin is not built, run `make tests_plugins`: %v", err)
			}
		}
		maps.Copy(plugin, values)
		written[manifest.ID] = plugin
	}
	if found != len(enabled) {
		t.Fatalf("%d of the %d plugins of the test are in %s/plugins", found, len(enabled), repo)
	}
	raw, err := json.Marshal(written)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func createEnvironment(repo, state string) []string {
	inherited := slices.DeleteFunc(os.Environ(), func(one string) bool {
		return strings.HasPrefix(one, "NUMEN_") || strings.HasPrefix(one, "XDG_") || strings.HasPrefix(one, "DBUS_")
	})
	return append(inherited,
		"HOME="+state,
		"XDG_CONFIG_HOME="+filepath.Join(state, "config"),
		"XDG_DATA_HOME="+filepath.Join(state, "data"),
		"XDG_CACHE_HOME="+filepath.Join(state, "cache"),
		"XDG_RUNTIME_DIR="+state,
		"NUMEN_PLUGINS_PATH="+filepath.Join(repo, "plugins"),
		"NUMEN_PLUGIN_REGISTRY_URL="+closedAddress,
		"NUMEN_OFFLINE=1",
	)
}

func logFiles(t *testing.T, state string) {
	t.Helper()
	files := os.DirFS(state)
	err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".log") {
			return err
		}
		raw, err := fs.ReadFile(files, path)
		if err == nil {
			t.Logf("%s:\n%s", path, raw)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}
