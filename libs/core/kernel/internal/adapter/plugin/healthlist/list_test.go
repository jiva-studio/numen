package healthlist_test

import (
	"context"
	"testing"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/healthlist"
)

const (
	atlasID   = "org.example.atlas"
	gazetteID = "org.example.gazette"
)

func receiveItems(t *testing.T, watch <-chan []plugindomain.HealthItem) []plugindomain.HealthItem {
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
	items := healthlist.NewHealthList()
	items.Set(plugindomain.HealthItem{PluginID: atlasID, Key: "tiles", Severity: plugindomain.HealthWarning, Text: "The tiles are old"})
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
	items := healthlist.NewHealthList()
	items.Set(plugindomain.HealthItem{PluginID: atlasID, Key: "tiles", Severity: plugindomain.HealthWarning, Text: "The tiles are old"})
	items.Set(plugindomain.HealthItem{PluginID: atlasID, Key: plugindomain.HealthKeyStart, Severity: plugindomain.HealthError, Text: "Failed to start"})
	items.Set(plugindomain.HealthItem{PluginID: gazetteID, Key: "names", Severity: plugindomain.HealthError, Text: "The names are missing"})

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

func TestAWatchGetsTheListAgainWhenOnlyAParamOfAnItemChanges(t *testing.T) {
	items := healthlist.NewHealthList()
	item := plugindomain.HealthItem{
		PluginID: atlasID, Key: "upload", Severity: plugindomain.HealthWarning, Text: "health.upload", Params: map[string]string{"count": "3"},
	}
	items.Set(item)
	watch := items.Watch(t.Context())
	receiveItems(t, watch)

	item.Params = map[string]string{"count": "4"}
	items.Set(item)

	if list := receiveItems(t, watch); len(list) != 1 || list[0].Params["count"] != "4" {
		t.Errorf("list = %+v, want the item with the count 4", list)
	}
}
