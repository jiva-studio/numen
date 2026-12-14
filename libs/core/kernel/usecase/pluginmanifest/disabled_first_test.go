package pluginmanifest

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func getHostWithADisabledPluginFirst() *manifestHost {
	contributes := func(name string) manifest.Contributes {
		return manifest.Contributes{
			SlotPoints:  []manifest.SlotPoint{{Slot: name + ".row", Title: "T"}},
			Keybindings: []manifest.Keybinding{{Key: "ctrl+k", Command: name + ".open"}},
		}
	}
	return &manifestHost{
		plugins: []manifest.DiscoveredPlugin{
			{Manifest: manifest.Manifest{ID: "org.example.off", Frontend: &manifest.Frontend{}, Contributes: contributes("off")}},
			{Manifest: manifest.Manifest{ID: "org.example.atlas", Frontend: &manifest.Frontend{}, Contributes: contributes("atlas")}},
		},
		disabled:  map[string]bool{"org.example.off": true},
		suspended: map[string]bool{"org.example.off": true},
	}
}

func TestADisabledPluginListedFirstHidesNoneOfTheEnabledOnes(t *testing.T) {
	manifests := New(getHostWithADisabledPluginFirst())

	if points := manifests.ListSlotPoints(); len(points) != 1 || points[0].PluginID != "org.example.atlas" {
		t.Errorf("slot points %+v, want the one of the atlas", points)
	}
	if keybindings := manifests.ListKeybindings(); len(keybindings) != 1 || keybindings[0].PluginID != "org.example.atlas" {
		t.Errorf("keybindings %+v, want the one of the atlas", keybindings)
	}
}

func TestGetParts_ReportsNothingOfADisabledPlugin(t *testing.T) {
	if parts := New(getHostWithADisabledPluginFirst()).GetParts("org.example.off"); parts.IsSuspended || parts.HasFrontend {
		t.Fatalf("got %+v, want no parts", parts)
	}
}
