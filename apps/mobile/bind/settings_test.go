package bind_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/apps/mobile/bind"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const (
	syncPlugin = "md.numen.tools.sync"
	// insecureServerKey is the key of the health item Numen Sync reports when its server address is plain http to
	// another computer.
	insecureServerKey = "insecure-server"
	// plainServerSettings names a server Numen Sync refuses, so the setting shows as a health item the page reads.
	plainServerSettings = `{"v":1,"md.numen.tools.sync":{"server":"http://sync.example.test"}}`
)

func TestACoreGivesThePluginsTheSettingsOfTheFileItIsGiven(t *testing.T) {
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

func TestACoreGivenNoSettingsFileGivesThePluginsTheirDefaults(t *testing.T) {
	core, dir := createCoreWithIdentity(t)
	writeSettingsFile(t, dir, plainServerSettings)
	port := startCore(t, core, dir)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	items := watchHealth(ctx, t, core, port)
	resumeCore(t, core)
	settle := time.After(3 * time.Second)
	for {
		select {
		case <-ctx.Done():
			t.Fatal("the health items stopped arriving")
		case <-settle:
			return
		case got := <-items:
			if hasInsecureServerItem(got) {
				t.Fatalf("a core given no settings file gave Numen Sync the server of %s", filepath.Join(dir, "numen.json"))
			}
		}
	}
}

func createCoreWithIdentity(t *testing.T) (*bind.Core, string) {
	t.Helper()
	core := bind.NewCore()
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

func startCore(t *testing.T, core *bind.Core, dir string) int {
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

func resumeCore(t *testing.T, core *bind.Core) {
	t.Helper()
	if err := core.Resume(); err != nil {
		t.Fatalf("resuming with a stored identity: %v", err)
	}
}

// watchHealth sends every list of health items the page of the phone would receive.
func watchHealth(ctx context.Context, t *testing.T, core *bind.Core, port int) <-chan []*v1.HealthItem {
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
