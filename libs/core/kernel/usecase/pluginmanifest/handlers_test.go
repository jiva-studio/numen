package pluginmanifest

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestListHandlers_ListsTheHandlersOfTheEnabledPluginsAsCommands(t *testing.T) {
	open := manifest.Handler{Command: "app:file.open", Title: "Open in Reader", When: "target.isFile"}
	share := manifest.Handler{Command: "app:file.share", Title: "Share"}
	voice := manifest.ConnectionType{ID: "voice", Operations: []string{"speech.dictate", "speech.read", "llm.chat"}}
	reader := manifest.Contributes{Handlers: []manifest.Handler{open, share}, ConnectionTypes: manifest.ConnectionTypes{voice}}
	host := &manifestHost{
		plugins: []manifest.DiscoveredPlugin{
			{Manifest: manifest.Manifest{ID: "org.example.off", Contributes: manifest.Contributes{Handlers: []manifest.Handler{open}}}},
			{Manifest: manifest.Manifest{ID: "org.example.reader", Name: "Reader", Contributes: reader}},
		},
		disabled: map[string]bool{"org.example.off": true},
	}

	got := New(host).ListHandlers()

	if len(got) != 2 {
		t.Fatalf("got %+v, want the two handlers of the reader", got)
	}
	for i, handler := range []manifest.Handler{open, share} {
		entry := got[i]
		if entry.PluginID != "org.example.reader" || entry.PluginName != "Reader" ||
			entry.Command.ID != handler.Command || entry.Command.Title != handler.Title || entry.Command.When != handler.When {
			t.Errorf("entry %d = %+v, want the handler %+v of the reader", i, entry, handler)
		}
		if !slices.Equal(entry.Contracts, []string{"speech", "llm"}) {
			t.Errorf("entry %d serves %v, want speech and llm", i, entry.Contracts)
		}
	}
}
