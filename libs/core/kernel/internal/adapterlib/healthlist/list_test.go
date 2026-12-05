package healthlist_test

import (
	"context"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/healthlist"
)

const (
	atlasID   = "org.example.atlas"
	gazetteID = "org.example.gazette"
)

func receiveItems(t *testing.T, watch <-chan []plugin.HealthItem) []plugin.HealthItem {
	t.Helper()
	select {
	case list := <-watch:
		return list
	case <-time.After(time.Second):
		t.Fatal("no list arrived")
		return nil
	}
}

func TestAWatchGetsTheListAtOnceAndAfterEachChange(t *testing.T) {
	items := healthlist.NewList()
	items.Set(plugin.HealthItem{PluginID: atlasID, Key: "tiles", Severity: plugin.HealthWarning, Text: "The tiles are old"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	watch := items.Watch(ctx)
	if list := receiveItems(t, watch); len(list) != 1 {
		t.Fatalf("first list = %+v, want the one item", list)
	}

	items.Remove(atlasID, "tiles")
	if list := receiveItems(t, watch); len(list) != 0 {
		t.Fatalf("list after the removal = %+v, want none", list)
	}
}

func TestRemovingAPluginKeepsTheItemsOfTheOthers(t *testing.T) {
	items := healthlist.NewList()
	items.Set(plugin.HealthItem{PluginID: atlasID, Key: "tiles", Severity: plugin.HealthWarning, Text: "The tiles are old"})
	items.Set(plugin.HealthItem{PluginID: atlasID, Key: plugin.HealthKeyStart, Severity: plugin.HealthError, Text: "Failed to start"})
	items.Set(plugin.HealthItem{PluginID: gazetteID, Key: "names", Severity: plugin.HealthError, Text: "The names are missing"})

	items.RemovePlugin(atlasID)

	list := items.ListItems()
	if len(list) != 1 || list[0].PluginID != gazetteID {
		t.Fatalf("items = %+v, want only the item of the other plugin", list)
	}
	items.RemoveAll()
	if list := items.ListItems(); len(list) != 0 {
		t.Errorf("items after removing all = %+v", list)
	}
}
