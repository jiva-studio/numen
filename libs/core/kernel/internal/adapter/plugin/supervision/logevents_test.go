package supervision

import (
	"errors"
	"maps"
	"strconv"
	"testing"
	"time"

	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func quoteAll(values map[string]string) map[string]string {
	quoted := make(map[string]string, len(values))
	for key, value := range values {
		quoted[key] = strconv.Quote(value)
	}
	return quoted
}

func checkOneEntry(t *testing.T, rec *outputRecorder, message string, properties map[string]string, numbers ...map[string]string) {
	t.Helper()
	entries := rec.List()
	if len(entries) != 1 {
		t.Fatalf("recorded %d entries, want one: %+v", len(entries), entries)
	}
	want := quoteAll(properties)
	for _, one := range numbers {
		maps.Copy(want, one)
	}
	if got := entries[0]; got.Level != domainlogs.LevelInfo || got.Source != domainlogs.SourceCore || got.Message != message || !maps.Equal(got.Properties, want) {
		t.Errorf("entry = %+v, want an info entry of the core %q with properties %v", got, message, want)
	}
}

func TestAStartEntryNamesTheRequestingPluginAndConnection(t *testing.T) {
	byPlugin := &outputRecorder{}
	starter := plugin.Holder{
		Who: plugin.WhoConnections, PluginID: "md.test.chat", ConnectionID: "orchard-assistant",
		Why: "lease.callTool", Params: map[string]string{"tool": "tree_count"},
	}
	RecordPluginStart(byPlugin.Record, "md.test.outline", starter, 1250*time.Millisecond)
	checkOneEntry(t, byPlugin, "Plugin started", map[string]string{
		"plugin": "md.test.outline", "requester": "Connections", "reason": "call tool tree_count",
		"requester_plugin": "md.test.chat", "requester_connection": "orchard-assistant",
	}, map[string]string{"durationMs": "1250"})

	byEvents := &outputRecorder{}
	RecordPluginStart(byEvents.Record, "md.test.outline", plugin.Holder{Who: plugin.WhoEvents, Why: "lease.changedFiles"}, 40500*time.Microsecond)
	checkOneEntry(t, byEvents, "Plugin started", map[string]string{"plugin": "md.test.outline", "requester": "Events", "reason": "files changed"}, map[string]string{"durationMs": "40.5"})
}

func TestAStopEntryNamesThePluginAndTheTimeTheStopTook(t *testing.T) {
	rec := &outputRecorder{}
	RecordPluginStop(rec.Record, "md.test.outline", 2*time.Second+125*time.Millisecond)
	checkOneEntry(t, rec, "Plugin stopped", map[string]string{"plugin": "md.test.outline"}, map[string]string{"durationMs": "2125"})
}

func TestADeliveryEntryNamesTheVaultAndTheFailure(t *testing.T) {
	rec := &outputRecorder{}
	RecordEventDelivery(rec.Record, "md.test.outline", "onFilesChanged:vault-1", "vault-1", errors.New("the index is closed"))
	checkOneEntry(t, rec, "Plugin event delivered", map[string]string{
		"plugin": "md.test.outline", "event": "onFilesChanged:vault-1", "vault": "vault-1", "error": "the index is closed",
	})
}

func TestADeliveryEntryOmitsTheVaultOfAnEventWithoutOne(t *testing.T) {
	rec := &outputRecorder{}
	RecordEventDelivery(rec.Record, "md.test.outline", "onCommand:run", "", nil)
	checkOneEntry(t, rec, "Plugin event delivered", map[string]string{"plugin": "md.test.outline", "event": "onCommand:run"})
}

func TestDependencyLogRecordsOnlyTerminalStates(t *testing.T) {
	t.Parallel()
	var entries []domainlogs.Entry
	record := func(entry domainlogs.Entry) { entries = append(entries, entry) }
	RecordDependencyStatus(record, "model", plugin.DependencyStatus{State: plugin.DependencyStateProvisioning})
	RecordDependencyStatus(record, "model", plugin.DependencyStatus{State: plugin.DependencyStateFailed, Error: "checksum mismatch"})
	RecordDependencyStatus(record, "model", plugin.DependencyStatus{State: plugin.DependencyStateReady})
	if len(entries) != 2 {
		t.Fatalf("entries = %v", entries)
	}
	if entries[0].Level != domainlogs.LevelError || entries[0].Properties["dependency"] != `"model"` || entries[0].Properties["error"] != `"checksum mismatch"` {
		t.Errorf("failure = %+v", entries[0])
	}
	if entries[1].Level != domainlogs.LevelInfo || entries[1].Message != "Plugin dependency ready" {
		t.Errorf("ready = %+v", entries[1])
	}
}

func TestLoggingCallbacksAcceptAMissingRecorder(t *testing.T) {
	RecordDependencyStatus(nil, "model", plugin.DependencyStatus{State: plugin.DependencyStateReady})
	RecordPluginStop(nil, mapsID, time.Second)
	ReportPluginFailure(nil)(plugin.Failure{PluginID: mapsID})
	rec := &outputRecorder{}
	ReportPluginFailure(rec.Record)(plugin.Failure{PluginID: mapsID, Reason: "failed"})
	if got := rec.List(); len(got) != 1 || got[0].Level != domainlogs.LevelError || got[0].Properties["plugin"] != strconv.Quote(mapsID) {
		t.Errorf("failure log = %+v", got)
	}
}

func TestPluginExitWithoutAStatusHasOnlyThePluginID(t *testing.T) {
	rec := &outputRecorder{}
	RecordPluginExit(rec.Record, mapsID, nil)
	if got := rec.List(); len(got) != 1 || got[0].Level != domainlogs.LevelError || len(got[0].Properties) != 1 || got[0].Properties["plugin"] != strconv.Quote(mapsID) {
		t.Errorf("exit log = %+v", got)
	}
}
