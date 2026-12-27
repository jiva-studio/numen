package core_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const (
	syncPlugin = "md.numen.sync"
	// insecureServerKey is the key of the health item Numen Sync reports when its server address is plain http to
	// another computer.
	insecureServerKey = "insecure-server"
	// plainServerSettings names a server Numen Sync refuses, so the setting shows as a health item the page reads.
	plainServerSettings = `{"v":1,"md.numen.sync":{"server":"http://sync.example.test"}}`
)

func TestCoreAppliesTheSettingsFileToPlugins(t *testing.T) {
	core, dir := createCoreWithIdentity(t)
	settings := writeSettingsFile(t, dir, plainServerSettings)
	core.SetSettingsFile(settings)
	port := startCore(t, core, dir)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	items := watchHealth(ctx, t, core, port)
	resumeCore(t, core)
	for {
		select {
		case <-ctx.Done():
			t.Fatalf("Numen Sync never reported the server of the settings file as %q", insecureServerKey)
		case got := <-items:
			if hasInsecureServerItem(got) {
				return
			}
		}
	}
}

func TestCoreWithoutANamedSettingsFileAppliesTheOneInItsFolder(t *testing.T) {
	core, dir := createCoreWithIdentity(t)
	writeSettingsFile(t, dir, plainServerSettings)
	port := startCore(t, core, dir)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	items := watchHealth(ctx, t, core, port)
	resumeCore(t, core)
	for {
		select {
		case <-ctx.Done():
			t.Fatalf("Numen Sync never reported the server of %s as %q", filepath.Join(dir, "numen.json"), insecureServerKey)
		case got := <-items:
			if hasInsecureServerItem(got) {
				return
			}
		}
	}
}

// A release build of the phone names no settings file. Numen Sync still records in the settings whether the host keeps
// it running: without that record it never lists the vaults of the account.
func TestNumenSyncRecordsWhetherItKeepsRunningOnAPhoneWithoutANamedSettingsFile(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	created := p.ask(t, numenv1connect.IdentityServiceCreateIdentityProcedure, map[string]any{"words": p.generateWords(t)})
	if code, hasError := created["error"]; hasError {
		t.Fatalf("CreateIdentity answered %v: %v", code, created["detail"])
	}

	// Reading the status reads whether the person chose Numen Sync, and that answer goes to the host before the status
	// is answered. The host meets the requirement identity of Numen Sync after CreateIdentity answers, so a read before
	// that is refused.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	waitFor(ctx, t, "the status of Numen Sync", func() bool {
		status, _ := p.send(t, "/"+p.core.GetServiceName("sync")+"/GetStatus", map[string]any{}, true)
		return status == http.StatusOK
	})

	path := filepath.Join(p.dir, "numen.json")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("Numen Sync recorded nothing in the settings of the phone: %v", err)
	}
	var settings struct {
		Sync map[string]any `json:"md.numen.sync"`
	}
	if err := json.Unmarshal(content, &settings); err != nil {
		t.Fatalf("the settings of the phone are %q: %v", content, err)
	}
	if kept, isThere := settings.Sync["kept"]; !isThere || kept != false {
		t.Errorf("%s holds %s, want Numen Sync recorded as not kept running", path, content)
	}
}

func createCoreWithIdentity(t *testing.T) (*core.Core, string) {
	t.Helper()
	core := core.NewCore()
	core.SetKeyVault(platformKeys{"identity": "record"})
	return core, t.TempDir()
}

func writeSettingsFile(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "numen.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing the settings: %v", err)
	}
	return path
}

func startCore(t *testing.T, core *core.Core, dir string) int {
	t.Helper()
	for _, named := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(named, os.Getenv(named))
	}
	port, err := core.Start(dir)
	if err != nil {
		t.Fatalf("starting: %v", err)
	}
	t.Cleanup(func() {
		http.DefaultClient.CloseIdleConnections()
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
	})
	return port
}

func resumeCore(t *testing.T, core *core.Core) {
	t.Helper()
	if err := core.Resume(); err != nil {
		t.Logf("resume: %v", err)
	}
}

func watchHealth(ctx context.Context, t *testing.T, core *core.Core, port int) <-chan []*v1.HealthItem {
	t.Helper()
	client := numenv1connect.NewPluginHealthServiceClient(
		&http.Client{Transport: bearerTransport{token: core.Token()}},
		fmt.Sprintf("http://127.0.0.1:%d", port),
	)
	stream, err := client.WatchHealth(ctx, connect.NewRequest(&v1.WatchHealthRequest{}))
	if err != nil {
		t.Fatalf("watching the health items: %v", err)
	}
	items := make(chan []*v1.HealthItem)
	go func() {
		defer func() {
			if err := stream.Close(); err != nil && ctx.Err() == nil {
				t.Errorf("closing the watch of the health items: %v", err)
			}
		}()
		for stream.Receive() {
			select {
			case items <- stream.Msg().GetItems():
			case <-ctx.Done():
				return
			}
		}
		if err := stream.Err(); err != nil && !errors.Is(err, context.Canceled) && ctx.Err() == nil {
			t.Errorf("watching the health items: %v", err)
		}
	}()
	return items
}

func hasInsecureServerItem(items []*v1.HealthItem) bool {
	for _, item := range items {
		if item.GetPluginId() == syncPlugin && item.GetKey() == insecureServerKey {
			return true
		}
	}
	return false
}

type bearerTransport struct{ token string }

func (b bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	sent := req.Clone(req.Context())
	sent.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(sent)
}

// platformKeys is the key store of the operating system, held in memory.
type platformKeys map[string]string

func (p platformKeys) Get(name string) (string, error) { return p[name], nil }

func (p platformKeys) Has(name string) bool {
	_, isThere := p[name]
	return isThere
}

func (p platformKeys) Set(name, value string) error {
	p[name] = value
	return nil
}

func (p platformKeys) Delete(name string) error {
	delete(p, name)
	return nil
}

func expectNoStart(t *testing.T, running *core.Core, dir, settings string) {
	t.Helper()
	for _, named := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(named, os.Getenv(named))
	}
	port, err := running.Start(dir)
	if err == nil {
		http.DefaultClient.CloseIdleConnections()
		if err := running.Stop(); err != nil {
			t.Error(err)
		}
		t.Fatalf("the core started on the settings file %s it cannot read", settings)
	}
	if port != 0 {
		t.Errorf("a start that failed answered the port %d", port)
	}
}

func TestACoreDoesNotStartOnANamedSettingsFileItCannotRead(t *testing.T) {
	dir := t.TempDir()
	writeSettingsFile(t, dir, plainServerSettings)
	named := filepath.Join(t.TempDir(), "phone.json")
	if err := os.WriteFile(named, []byte(`{"v":1,`), 0o600); err != nil {
		t.Fatal(err)
	}
	running := core.NewCore()
	running.SetSettingsFile(named)

	expectNoStart(t, running, dir, named)
}

func TestACoreWritesASettingItIgnoresToTheLog(t *testing.T) {
	running, dir := createCoreWithIdentity(t)
	writeSettingsFile(t, dir, `{"v":1,"app":{"appearance":{"textScale":9}}}`)
	startCore(t, running, dir)

	paths, err := filepath.Glob(filepath.Join(dir, "logs", "numen-*.jsonl"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("log files = %v, %v; want one", paths, err)
	}
	var logged strings.Builder
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		logged.Write(content)
	}
	if !strings.Contains(logged.String(), "9 is out of range 0.8..1.75; the value is ignored") {
		t.Errorf("the log does not name the ignored setting: %s", logged.String())
	}
}
