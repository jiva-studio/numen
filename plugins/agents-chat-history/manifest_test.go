package history_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chathistory"
	history "github.com/jiva-studio/numen/plugins/agents-chat-history"
)

func TestManifestHasTheIdAndTheServiceOtherPluginsCall(t *testing.T) {
	var manifest struct {
		ID       string   `json:"id"`
		Services []string `json:"services"`
	}
	if err := json.Unmarshal(history.Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ID != chathistory.PluginID {
		t.Errorf("id = %q, want %q", manifest.ID, chathistory.PluginID)
	}
	if !slices.Contains(manifest.Services, chathistory.PluginID) {
		t.Errorf("services = %v, want %s among them", manifest.Services, chathistory.PluginID)
	}
}
