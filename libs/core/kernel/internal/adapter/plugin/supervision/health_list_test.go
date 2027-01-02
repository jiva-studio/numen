package supervision_test

import (
	"context"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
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

func TestHealthAdmissionReplacesOnlyTheReportingPluginsWarning(t *testing.T) {
	items := supervision.NewHealthList()
	items.Set(plugindomain.HealthItem{PluginID: atlasID, Key: plugindomain.HealthKeyStart, Severity: plugindomain.HealthError})
	items.Set(plugindomain.HealthItem{PluginID: gazetteID, Key: "tiles", Severity: plugindomain.HealthWarning})
	warning := plugindomain.HealthItem{PluginID: atlasID, Key: "tiles", Severity: plugindomain.HealthWarning}
	if !items.SetWithin(warning, 1) {
		t.Fatal("the first warning was rejected")
	}
	warning.Key = "other"
	if items.SetWithin(warning, 1) {
		t.Error("an extra warning was admitted")
	}
	warning.Severity = plugindomain.HealthError
	if !items.SetWithin(warning, 1) {
		t.Error("the error was rejected")
	}
	got := items.ListItems()
	if len(got) != 3 || got[0].Key != plugindomain.HealthKeyStart || got[1].PluginID != gazetteID ||
		got[1].Key != "tiles" || got[2].PluginID != atlasID || got[2].Key != "other" {
		t.Errorf("items = %+v", got)
	}
}

func TestHealthReportsRetainTheLatestClearsAndForgetReactivatedKeys(t *testing.T) {
	items := supervision.NewHealthList()
	for i := range 257 {
		items.Remove(atlasID, "key-"+strconv.Itoa(i))
	}
	reports := items.WatchReports(t.Context())
	got := receiveItems(t, reports)
	if len(got) != 256 || got[0].Key != "key-1" || got[255].Key != "key-256" {
		t.Fatalf("clears = %v", got)
	}
	item := plugindomain.HealthItem{PluginID: atlasID, Key: "key-1", Severity: plugindomain.HealthWarning}
	items.Set(item)
	items.Set(item)
	got = receiveItems(t, reports)
	if len(got) != 256 || got[0].Severity != plugindomain.HealthWarning || got[1].Key != "key-2" {
		t.Errorf("reports = %v", got)
	}
	items.RemoveAll()
	if got := receiveItems(t, reports); len(got) != 0 {
		t.Errorf("reports = %v", got)
	}
}

func TestAWatchGetsTheListAtOnceAndAfterEachChange(t *testing.T) {
	items := supervision.NewHealthList()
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

func TestOnlyWindowReportsIncludeClearedPluginKeys(t *testing.T) {
	items := supervision.NewHealthList()
	items.Remove(atlasID, "tiles")
	items.Remove(atlasID, "tiles")
	items.Remove(gazetteID, plugindomain.HealthKeyConfigure)
	if got := receiveItems(t, items.Watch(t.Context())); len(got) != 0 {
		t.Fatalf("active items = %v, want none", got)
	}
	reports := items.WatchReports(t.Context())
	if got := receiveItems(t, reports); len(got) != 1 || got[0].Key != "tiles" || got[0].Severity != plugindomain.HealthOK {
		t.Fatalf("reports = %v, want one confirmed clear", got)
	}
	items.RemovePlugin(atlasID)
	if got := receiveItems(t, reports); len(got) != 0 {
		t.Errorf("reports = %v, want none after removing the plugin", got)
	}
}

func TestRemovingAPluginKeepsTheItemsOfTheOthers(t *testing.T) {
	items := supervision.NewHealthList()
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
	items := supervision.NewHealthList()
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

func TestHealthWatchesIgnoreDuplicateReportsAndRemoval(t *testing.T) {
	items := supervision.NewHealthList()
	watch := items.WatchReports(t.Context())
	receiveItems(t, watch)
	item := plugindomain.HealthItem{PluginID: atlasID, Key: "tiles", Severity: plugindomain.HealthWarning}
	items.Set(item)
	receiveItems(t, watch)
	items.Set(item)
	items.RemovePlugin(gazetteID)
	select {
	case list := <-watch:
		t.Errorf("unexpected update = %+v", list)
	default:
	}
	items.Set(plugindomain.HealthItem{PluginID: atlasID, Key: "first"})
	items.Set(plugindomain.HealthItem{PluginID: atlasID, Key: "second"})
	if got := receiveItems(t, watch); len(got) != 3 {
		t.Errorf("latest update = %+v, want all three items", got)
	}
}

func TestHealthCancellationOnlyClosesTheRequestedWatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := supervision.NewHealthList()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		other, stop := context.WithCancel(t.Context())
		defer stop()
		first := items.Watch(ctx)
		second := items.Watch(other)
		<-first
		<-second
		cancel()
		synctest.Wait()
		if _, ok := <-first; ok {
			t.Fatal("the canceled watch is still open")
		}
		items.Set(plugindomain.HealthItem{PluginID: atlasID, Key: "tiles"})
		if got := <-second; len(got) != 1 {
			t.Errorf("second watch = %+v, want the new item", got)
		}
	})
}
