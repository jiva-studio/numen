package pluginmanifest

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestListHandlers_ListsTheHandlersOfTheEnabledPluginsAsCommands(t *testing.T) {
	open := manifest.Handler{Command: "app:file.open", Title: "Open in Reader", When: "target.isFile"}
	share := manifest.Handler{Command: "app:file.share", Title: "Share"}
	host := &manifestHost{
		plugins: []manifest.DiscoveredPlugin{
			{Manifest: manifest.Manifest{ID: "org.example.off", Contributes: manifest.Contributes{Handlers: []manifest.Handler{open}}}},
			{Manifest: manifest.Manifest{ID: "org.example.reader", Name: "Reader", Contributes: manifest.Contributes{Handlers: []manifest.Handler{open, share}}}},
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
	}
}
