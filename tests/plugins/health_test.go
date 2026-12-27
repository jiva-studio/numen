package plugins

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const syncPlugin = "numen-sync"

type healthItem struct {
	PluginID string `json:"pluginId"`
	Key      string `json:"key"`
	Severity string `json:"severity"`
	Text     string `json:"text"`
	Action   struct {
		Command string            `json:"command"`
		Values  map[string]string `json:"values"`
	} `json:"action"`
}

func TestAnUnknownModelOffersTheSettingOfTheSource(t *testing.T) {
	c := startCore(t, map[string]string{"Beds.md": "Rows of beans.\n"}, map[string]map[string]any{
		embeddingsPlugin: {"source": "local", "model": "garden/unknown"},
	})

	item := c.waitForHealthItem(t, "md.numen.engines.embeddings", "source")

	if item.Severity != "HEALTH_SEVERITY_ERROR" || !strings.HasPrefix(item.Text, `No profile for the model "garden/unknown"`) {
		t.Errorf("the item is %+v, want the error of the unknown model", item)
	}
	item.expectSettings(t, "source")
}

func TestAServerWithoutHTTPSOffersTheSettingOfTheServer(t *testing.T) {
	c := startCore(t, nil, map[string]map[string]any{syncPlugin: {"server": "http://sync.garden.test"}})
	// Numen Sync runs only on a device with an identity.
	c.createIdentity(t)
	c.restart(t)

	if err := c.call(t.Context(), "md.numen.sync/ListVaults", struct{}{}, &struct{}{}); err == nil {
		t.Error("Numen Sync listed the vaults without a server")
	}

	item := c.waitForHealthItem(t, "md.numen.sync", "insecure-server")
	if item.Severity != "HEALTH_SEVERITY_WARNING" || item.Text != "Numen Sync is off: the sync server address is not https" {
		t.Errorf("the item is %+v, want the warning of the address", item)
	}
	item.expectSettings(t, "server")
}

// createIdentity keeps the key in the folder of the test: Linux without a session bus has no keychain, and the settings
// file of the user configuration folder, not the one of startCore, chooses a plaintext file.
func (c *core) createIdentity(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the key would go to the keychain of this computer")
	}
	folder := filepath.Join(c.state, "config", "numen")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "numen.json"), []byte(`{"v":1,"app":{"keys":{"credentialsFile":"plaintext"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := c.createCommand(t.Context(), "identity", "create").CombinedOutput(); err != nil {
		t.Fatalf("numen identity create: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(folder, "credentials", "credentials.json")); err != nil {
		t.Fatalf("the key is not in the folder of the test: %v", err)
	}
}

func (item healthItem) expectSettings(t *testing.T, setting string) {
	t.Helper()
	want := map[string]string{"plugin": item.PluginID, "setting": setting}
	if item.Action.Command != "app:settings.open" || !maps.Equal(item.Action.Values, want) {
		t.Errorf("the action is %+v, want the settings at %v", item.Action, want)
	}
}

func (c *core) waitForHealthItem(t *testing.T, pluginID, key string) healthItem {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), startLimit)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://numen/numen.v1.PluginHealthService/WatchHealth",
		bytes.NewReader([]byte("\x00\x00\x00\x00\x02{}")))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/connect+json")
	response, err := c.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	var last []healthItem
	for {
		items, err := readHealthItems(response.Body)
		if err != nil {
			t.Fatalf("the core has no health item %s of %s: %v, the last items are %+v", key, pluginID, err, last)
		}
		for _, item := range items {
			if item.PluginID == pluginID && item.Key == key {
				return item
			}
		}
		last = items
	}
}

// readHealthItems reads one message of the Connect stream: a byte of flags, the length and the JSON.
func readHealthItems(stream io.Reader) ([]healthItem, error) {
	var head struct {
		Flags  uint8
		Length uint32
	}
	if err := binary.Read(stream, binary.BigEndian, &head); err != nil {
		return nil, err
	}
	raw := make([]byte, head.Length)
	if _, err := io.ReadFull(stream, raw); err != nil {
		return nil, err
	}
	var message struct {
		Items []healthItem `json:"items"`
	}
	if err := json.Unmarshal(raw, &message); err != nil {
		return nil, err
	}
	return message.Items, nil
}
