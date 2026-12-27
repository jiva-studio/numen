// Package plugins runs plugins in the real core: each test starts `numen serve` on a temporary vault and calls a
// plugin the way its users do. `make tests_plugins` builds the binaries the tests start.
package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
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

// core is a running `numen serve` with the vault it shows.
type core struct {
	vault  string
	client *http.Client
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

// startCore writes the notes to a new vault and opens it with `numen serve`, with the plugins of the folders of
// settings enabled and every other plugin disabled. It returns when the vault is indexed.
func startCore(t *testing.T, notes map[string]string, settings map[string]map[string]any) *core {
	t.Helper()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	c := &core{vault: createVault(t, "garden", notes)}
	writeSettings(t, repo, filepath.Join(state, "numen.json"), settings)

	socket := filepath.Join(state, "serve.sock")
	c.client = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", socket)
		},
	}}
	t.Cleanup(c.client.CloseIdleConnections)

	numen := func(ctx context.Context, args ...string) *exec.Cmd {
		locations := []string{
			"--registry", filepath.Join(state, "vaults.json"), "--index", filepath.Join(state, "index.db"), "--socket", socket,
		}
		cmd := exec.CommandContext(ctx, filepath.Join(repo, "tests/plugins/bin/numen"), append(locations, args...)...)
		cmd.Env = createEnvironment(repo, state)
		return cmd
	}
	if out, err := numen(t.Context(), "vault", "add", c.vault, "--name", "garden").CombinedOutput(); err != nil {
		t.Fatalf("numen vault add: %v\n%s", err, out)
	}

	started := time.Now()
	ctx, stop := context.WithCancel(context.WithoutCancel(t.Context()))
	serve := numen(ctx, "serve", "garden")
	var output bytes.Buffer
	serve.Stdout, serve.Stderr = &output, &output
	serve.Cancel = func() error { return serve.Process.Signal(syscall.SIGTERM) }
	serve.WaitDelay = stopLimit
	if err := serve.Start(); err != nil {
		stop()
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- serve.Wait() }()
	t.Cleanup(func() {
		stop()
		if err := <-exited; !errors.Is(err, context.Canceled) {
			t.Errorf("numen serve did not end cleanly: %v", err)
		}
		if t.Failed() {
			t.Logf("numen serve:\n%s", output.String())
			logFiles(t, state)
		}
	})

	c.waitUntilIndexed(t, exited)
	t.Logf("numen serve was ready in %s", time.Since(started).Round(time.Millisecond))
	return c
}

func (c *core) waitUntilIndexed(t *testing.T, exited chan error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), startLimit)
	defer cancel()
	poll := time.NewTicker(pollInterval)
	defer poll.Stop()
	for {
		var state vaultState
		err := c.call(ctx, "numen.v1.VaultService/GetVaultState", &state)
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
	if err := c.call(t.Context(), "numen.v1.VaultService/GetVaultState", &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func (c *core) call(ctx context.Context, method string, answer any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://numen/"+method, strings.NewReader("{}"))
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

// writeSettings sets every address a manifest has as a default to closedAddress, so no plugin reaches a server of Numen.
func writeSettings(t *testing.T, repo, path string, enabled map[string]map[string]any) {
	t.Helper()
	manifests, err := filepath.Glob(filepath.Join(repo, "plugins/*/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	written := map[string]any{"v": 1}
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
		for key, value := range values {
			plugin[key] = value
		}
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

// createEnvironment keeps the run in the state folder and off the network and the session bus of the machine.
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
	err := filepath.WalkDir(state, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".log" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err == nil {
			t.Logf("%s:\n%s", filepath.Base(path), raw)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}
