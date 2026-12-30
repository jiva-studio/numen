package plugins

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const syncPlugin = "numen-sync"

type healthItem struct {
	PluginID string            `json:"pluginId"`
	Key      string            `json:"key"`
	Severity string            `json:"severity"`
	Text     string            `json:"text"`
	Params   map[string]string `json:"params"`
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

	if item.Severity != "HEALTH_SEVERITY_ERROR" || item.Text != "health.noProfile" || item.Params["model"] != "garden/unknown" {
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
	if item.Severity != "HEALTH_SEVERITY_WARNING" || item.Text != "health.insecureServer" {
		t.Errorf("the item is %+v, want the warning of the address", item)
	}
	item.expectSettings(t, "server")
}

func (c *core) createIdentity(t *testing.T) string {
	t.Helper()
	out := c.runIdentityCommand(t, "create", "")
	for line := range strings.Lines(out) {
		if words, isWords := strings.CutPrefix(line, "words "); isWords {
			c.words = strings.TrimSpace(words)
			return c.words
		}
	}
	t.Fatalf("numen identity create printed no recovery words:\n%s", out)
	return ""
}

func (c *core) restoreIdentity(t *testing.T, words string) {
	t.Helper()
	c.words = words
	c.runIdentityCommand(t, "restore", words)
}

func (c *core) runIdentityCommand(t *testing.T, name, input string) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the key would go to the keychain of this computer")
	}
	// Linux without a session bus has no keychain. The key store reads its mode from the settings file of the user
	// configuration folder, not from the one of startCore.
	folder := filepath.Join(c.state, "config", "numen")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "numen.json"), []byte(`{"v":1,"app":{"keys":{"credentialsFile":"plaintext"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	command := c.createCommand(t.Context(), "identity", name)
	command.Stdin = strings.NewReader(input)
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("numen identity %s: %v\n%s", name, err, out)
	}
	if _, err := os.Stat(filepath.Join(folder, "credentials", "credentials.json")); err != nil {
		t.Fatalf("the key is not in the folder of the test: %v", err)
	}
	return string(out)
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
	stream := c.openStream(t, "numen.v1.PluginHealthService/WatchHealth")
	var last []healthItem
	for {
		var message struct {
			Items []healthItem `json:"items"`
		}
		if err := readStreamMessage(stream, &message); err != nil {
			t.Fatalf("the core has no health item %s of %s: %v, the last items are %+v", key, pluginID, err, last)
		}
		for _, item := range message.Items {
			if item.PluginID == pluginID && item.Key == key {
				return item
			}
		}
		last = message.Items
	}
}
