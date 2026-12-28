package plugin_test

import (
	"context"
	"io"
	"maps"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	catalogmanifest "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/protocol"
)

const (
	startedMessage   = "Plugin started"
	deliveredMessage = "Plugin event delivered"
)

// hostLog is the application log the plugin host writes to.
type hostLog struct {
	mu      sync.Mutex
	entries []domainlogs.Entry
}

func (l *hostLog) record(entry domainlogs.Entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, entry)
}

func (l *hostLog) listEntries(message string) []domainlogs.Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	var found []domainlogs.Entry
	for _, entry := range l.entries {
		if entry.Message == message {
			found = append(found, entry)
		}
	}
	return found
}

func openHostLog(host *pluginhost.Host) *hostLog {
	log := &hostLog{}
	host.Supervision.Processes.Output.Set(log.record)
	return log
}

func markdownTaker() catalogmanifest.Manifest {
	return catalogmanifest.Manifest{ActivationEvents: []catalogmanifest.ActivationEvent{
		{Event: catalogmanifest.ActivationEventFilesChanged + ":text/markdown"},
		{Event: catalogmanifest.ActivationEventIndexChanged},
	}}
}

func emitMarkdownChange(t *testing.T, host *pluginhost.Host, vaultID string) {
	t.Helper()
	host.Management.Events.EmitFilesChanged(vaultID, []domain.FileType{{Content: "text/markdown"}})
	flushEvents(t, host)
}

func flushEvents(t *testing.T, host *pluginhost.Host) {
	t.Helper()
	if err := host.Management.Events.GetEventBus().Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func quote(values map[string]string) map[string]string {
	quoted := make(map[string]string, len(values))
	for key, value := range values {
		quoted[key] = strconv.Quote(value)
	}
	return quoted
}

func listDeliveries(log *hostLog, pluginID, event string) []domainlogs.Entry {
	var found []domainlogs.Entry
	for _, entry := range log.listEntries(deliveredMessage) {
		if entry.Properties["plugin"] == strconv.Quote(pluginID) && entry.Properties["event"] == strconv.Quote(event) {
			found = append(found, entry)
		}
	}
	return found
}

func checkDelivery(t *testing.T, log *hostLog, pluginID, event string) {
	t.Helper()
	entries := listDeliveries(log, pluginID, event)
	if len(entries) != 1 {
		t.Fatalf("the log holds %d delivery entries of %s to %s, want one; all: %+v", len(entries), event, pluginID, log.listEntries(deliveredMessage))
	}
	want := quote(map[string]string{"plugin": pluginID, "event": event, "vault": "vault-1"})
	if got := entries[0]; got.Level != domainlogs.LevelInfo || got.Source != domainlogs.SourceCore || !maps.Equal(got.Properties, want) {
		t.Errorf("the delivery entry of %s to %s = %+v, want level info, source core and properties %v", event, pluginID, got, want)
	}
}

func TestEachDeliveredEventIsLoggedWithThePluginTheEventAndTheVault(t *testing.T) {
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{"md.test.outline": markdownTaker(), "md.test.glossary": markdownTaker()},
		map[string]int{"md.test.outline": servePlugin(t, &eventRecorder{}), "md.test.glossary": servePlugin(t, &eventRecorder{})},
	)
	log := openHostLog(host)

	emitMarkdownChange(t, host, "vault-1")
	host.Management.Events.EmitEvent(protocol.GetIndexChangedEvent("vault-1"))
	flushEvents(t, host)

	for _, event := range []string{protocol.GetFilesChangedEvent("vault-1"), protocol.GetIndexChangedEvent("vault-1")} {
		for _, id := range []string{"md.test.outline", "md.test.glossary"} {
			checkDelivery(t, log, id, event)
		}
	}
	if got := len(log.listEntries(deliveredMessage)); got != 4 {
		t.Errorf("the log holds %d delivery entries, want 4", got)
	}
}

func TestAFailedDeliveryIsLoggedWithItsFailure(t *testing.T) {
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{"md.test.outline": markdownTaker(), "md.test.glossary": markdownTaker()},
		map[string]int{
			"md.test.outline":  servePlugin(t, &eventRecorder{}),
			"md.test.glossary": servePlugin(t, &eventRecorder{reason: "the index is closed"}),
		},
	)
	log := openHostLog(host)
	event := protocol.GetIndexChangedEvent("vault-1")

	_, err := host.Management.Events.TriggerEvent(t.Context(), event)
	if err == nil || !strings.Contains(err.Error(), "the index is closed") || !strings.Contains(err.Error(), "md.test.glossary") {
		t.Fatalf("TriggerEvent() = %v, want the failure of md.test.glossary", err)
	}

	failed := listDeliveries(log, "md.test.glossary", event)
	if len(failed) != 1 {
		t.Fatalf("the log holds %d delivery entries of the refusing plugin, want one; all: %+v", len(failed), log.listEntries(deliveredMessage))
	}
	if failed[0].Level != domainlogs.LevelInfo || !strings.Contains(failed[0].Properties["error"], "the index is closed") {
		t.Errorf("the failed delivery entry = %+v, want level info and an error naming the refusal", failed[0])
	}
	checkDelivery(t, log, "md.test.outline", event)
}

func TestAnEventWhosePluginCouldNotStartWritesNoDeliveryEntry(t *testing.T) {
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{"md.test.outline": markdownTaker()},
		map[string]int{"md.test.outline": servePlugin(t, &eventRecorder{})},
	)
	host.Supervision.Processes.SetLauncher(failLaunching)
	log := openHostLog(host)

	if _, err := host.Management.Events.TriggerEvent(t.Context(), protocol.GetIndexChangedEvent("vault-1")); err == nil {
		t.Fatal("TriggerEvent() succeeded for a plugin that could not start")
	}

	if got := log.listEntries(deliveredMessage); len(got) != 0 {
		t.Errorf("the log holds delivery entries %+v for a plugin that never started", got)
	}
	if got := log.listEntries(startedMessage); len(got) != 0 {
		t.Errorf("the log holds start entries %+v for a plugin that never started", got)
	}
}

func TestAStartOfAPluginIsLoggedWithWhoStartedItAndWhy(t *testing.T) {
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{"md.test.outline": markdownTaker()},
		map[string]int{"md.test.outline": servePlugin(t, &eventRecorder{})},
	)
	log := openHostLog(host)

	emitMarkdownChange(t, host, "vault-1")

	starts := log.listEntries(startedMessage)
	if len(starts) != 1 {
		t.Fatalf("the log holds %d start entries, want one; all: %+v", len(starts), starts)
	}
	want := quote(map[string]string{"plugin": "md.test.outline", "requester": "Events", "reason": "files changed"})
	if got := starts[0]; got.Level != domainlogs.LevelInfo || got.Source != domainlogs.SourceCore || !maps.Equal(takeDuration(t, got.Properties), want) {
		t.Errorf("the start entry = %+v, want level info, source core and properties %v", got, want)
	}

	emitMarkdownChange(t, host, "vault-1")

	if got := len(log.listEntries(startedMessage)); got != 1 {
		t.Errorf("an event for the running plugin made the log hold %d start entries, want still one", got)
	}
	if got := len(listDeliveries(log, "md.test.outline", protocol.GetFilesChangedEvent("vault-1"))); got != 2 {
		t.Errorf("the log holds %d delivery entries after two events, want 2", got)
	}
}

func checkStartCause(t *testing.T, host *pluginhost.Host, pluginID, want string) {
	t.Helper()
	sup, isKnown := host.Management.Activation.GetSupervisor(pluginID)
	if !isKnown {
		t.Fatalf("%s has no supervisor", pluginID)
	}
	usage, isRunning := sup.GetUsage()
	if !isRunning {
		t.Fatalf("%s does not run after its event", pluginID)
	}
	if usage.StartedBy.Who != plugindomain.WhoEvents || usage.StartedBy.Why != want || strings.Contains(usage.StartedBy.Why, "vault-1") {
		t.Errorf("%s was started by %q because %q, want %q because %q", pluginID, usage.StartedBy.Who, usage.StartedBy.Why, plugindomain.WhoEvents, want)
	}
}

func TestAPluginWokenByChangedFilesWasStartedBecauseFilesChanged(t *testing.T) {
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{"md.test.outline": markdownTaker()},
		map[string]int{"md.test.outline": servePlugin(t, &eventRecorder{})},
	)

	emitMarkdownChange(t, host, "vault-1")

	checkStartCause(t, host, "md.test.outline", "lease.changedFiles")
}

func TestAPluginWokenByAChangedIndexWasStartedBecauseTheIndexChanged(t *testing.T) {
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{"md.test.outline": markdownTaker()},
		map[string]int{"md.test.outline": servePlugin(t, &eventRecorder{})},
	)

	host.Management.Events.EmitEvent(protocol.GetIndexChangedEvent("vault-1"))
	flushEvents(t, host)

	checkStartCause(t, host, "md.test.outline", "lease.changedIndex")
}

func launchWritingOutput(t *testing.T, before, after string) supervision.Launcher {
	t.Helper()
	pingPort := wiretest.ServeHostPing(t)
	return func(ctx context.Context, _ catalogmanifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		cmd := wiretest.NewIdleCommand(context.WithoutCancel(ctx))
		if err := cmd.Start(); err != nil {
			return nil, nil, err
		}
		t.Cleanup(func() { wiretest.KillProcess(t, cmd.Process) })
		output := before + "NUMEN_READY port=" + strconv.Itoa(pingPort) + "\n" + after
		return cmd.Process, io.NopCloser(strings.NewReader(output)), nil
	}
}

func TestAStartLogsTheOutputAfterTheReadyLine(t *testing.T) {
	host := newDiscoveredHost(t)
	log := openHostLog(host)
	host.Supervision.Processes.SetLauncher(launchWritingOutput(t, "loading model kestrel-small\n", "model kestrel-small loaded\n"))

	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive: %v", err)
	}

	wiretest.WaitUntil(t, "the line the plugin wrote after its ready line in the log", func() bool {
		return len(log.listEntries("model kestrel-small loaded")) == 1
	})
}

func TestAStartAcceptsALineLongerThan64KBBeforeTheReadyLine(t *testing.T) {
	host := newDiscoveredHost(t)
	host.Supervision.Processes.SetLauncher(launchWritingOutput(t, strings.Repeat("k", 70*1024)+"\n", ""))

	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive of a plugin that wrote a 70 KB line before its ready line: %v", err)
	}
}

const exitedMessage = "Plugin exited"

func startSamplePlugin(t *testing.T, host *pluginhost.Host) *exec.Cmd {
	t.Helper()
	cmd := wiretest.NewIdleCommand(context.WithoutCancel(t.Context()))
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the plugin process: %v", err)
	}
	t.Cleanup(func() { wiretest.KillProcess(t, cmd.Process) })
	host.Supervision.Processes.SetLauncher(launchProcess(cmd, wiretest.ServeHostPing(t)))
	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive: %v", err)
	}
	return cmd
}

func getKilledStatus() string {
	if runtime.GOOS == "windows" {
		return "exit status 1"
	}
	return "signal: killed"
}

func TestAPluginProcessThatEndsOnItsOwnIsLoggedWithHowItEnded(t *testing.T) {
	host := newDiscoveredHost(t)
	log := openHostLog(host)
	cmd := startSamplePlugin(t, host)

	wiretest.KillProcess(t, cmd.Process)

	wiretest.WaitUntil(t, "the exit of the plugin in the log", func() bool {
		return len(log.listEntries(exitedMessage)) == 1
	})
	want := quote(map[string]string{"plugin": "org.example.sample", "status": getKilledStatus()})
	if got := log.listEntries(exitedMessage)[0]; got.Level != domainlogs.LevelError || got.Source != domainlogs.SourceCore || !maps.Equal(got.Properties, want) {
		t.Errorf("the exit entry = %+v, want level error, source core and properties %v", got, want)
	}
}

func takeDuration(t *testing.T, properties map[string]string) map[string]string {
	t.Helper()
	others := maps.Clone(properties)
	took, err := strconv.ParseFloat(others["durationMs"], 64)
	if err != nil || took < 0 {
		t.Errorf("the entry holds the duration %q, want the milliseconds the action took", others["durationMs"])
	}
	delete(others, "durationMs")
	return others
}

func TestAStopTheHostMakesIsLoggedWithHowLongItTook(t *testing.T) {
	host := newDiscoveredHost(t)
	log := openHostLog(host)
	startSamplePlugin(t, host)

	if err := host.Management.Teardown.StopPlugin(t.Context(), "org.example.sample"); err != nil {
		t.Fatalf("StopPlugin: %v", err)
	}

	stops := log.listEntries("Plugin stopped")
	if len(stops) != 1 {
		t.Fatalf("the log holds %d stop entries, want one; all: %+v", len(stops), stops)
	}
	want := quote(map[string]string{"plugin": "org.example.sample"})
	if got := stops[0]; got.Level != domainlogs.LevelInfo || got.Source != domainlogs.SourceCore || !maps.Equal(takeDuration(t, got.Properties), want) {
		t.Errorf("the stop entry = %+v, want level info, source core and properties %v", got, want)
	}
}

func TestAPluginTheHostStopsWritesNoExitEntry(t *testing.T) {
	host := newDiscoveredHost(t)
	log := openHostLog(host)
	startSamplePlugin(t, host)

	if err := host.Management.Teardown.StopPlugin(t.Context(), "org.example.sample"); err != nil {
		t.Fatalf("StopPlugin: %v", err)
	}

	if got := log.listEntries(exitedMessage); len(got) != 0 {
		t.Errorf("the log holds exit entries %+v for a plugin the host stopped", got)
	}
}
