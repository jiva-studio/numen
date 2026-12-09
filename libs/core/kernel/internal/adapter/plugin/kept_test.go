package plugin_test

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/servicebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	catalogmanifest "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/protocol"
)

const (
	unchosenPlugin  = "org.example.ledger"
	unchosenService = "org.example.LedgerService"
)

func newPersistentHost(t *testing.T, recorder *eventRecorder, settings map[string]any) keptHost {
	t.Helper()
	clock := testsupport.NewClock()
	host := newEventHostWithClock(t, clock, map[string]catalogmanifest.Manifest{
		unchosenPlugin: {
			Backend:          catalogmanifest.Backend{Lifecycle: catalogmanifest.LifecyclePersistent},
			Services:         []string{unchosenService},
			ActivationEvents: []catalogmanifest.ActivationEvent{{Event: catalogmanifest.ActivationEventFilesChanged}},
		},
	}, map[string]int{unchosenPlugin: servePlugin(t, nil)})
	host.Management.Settings.SetSettings(map[string]map[string]any{unchosenPlugin: settings})
	launcher := &keptLauncher{t: t, port: servePlugin(t, recorder)}
	host.Supervision.Processes.SetLauncher(func(ctx context.Context, p catalogmanifest.DiscoveredPlugin, port int, token string) (*os.Process, io.ReadCloser, error) {
		return launcher.launch(ctx, p, port, token)
	})
	policy := lifecycle.DefaultActivationPolicy()
	policy.Timeout = keptStartLimit
	host.Supervision.Processes.SetActivationPolicy(policy)
	host.Management.Keeper.KeepAll(t.Context())
	return keptHost{Host: host, clock: clock, launcher: launcher}
}

func newUnchosenHost(t *testing.T, recorder *eventRecorder) keptHost {
	t.Helper()
	return newPersistentHost(t, recorder, map[string]any{settingsdomain.HostFieldKept: false})
}

func newUnansweredHost(t *testing.T, recorder *eventRecorder) keptHost {
	t.Helper()
	return newPersistentHost(t, recorder, map[string]any{})
}

func (h keptHost) callWindow(t *testing.T, header http.Header) (int, string) {
	t.Helper()
	window := httptest.NewServer(servicebridge.Open(h.Management.Activation, h.Management.Registry, h.Management.Registry))
	t.Cleanup(window.Close)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, window.URL+"/"+unchosenService+"/GetStatus", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	maps.Copy(request.Header, header)
	res, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Body.Close(); err != nil {
		t.Error(err)
	}
	return res.StatusCode, string(answer)
}

func (h keptHost) emitFileChange(t *testing.T) {
	t.Helper()
	h.Management.Events.EmitFilesChanged("vault-1", []domain.FileType{{Content: "text/markdown"}})
	if err := h.Management.Events.GetEventBus().Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func withoutStart() http.Header {
	return http.Header{servicebridge.StartPluginHeader: {servicebridge.StartPluginNever}}
}

func TestAPersistentBackendItsPluginAskedNotToKeepIsNotStartedWithTheApplication(t *testing.T) {
	host := newUnchosenHost(t, nil)

	time.Sleep(quietPeriod)

	if host.isRunning(unchosenPlugin) || host.launcher.launches.Load() != 0 {
		t.Errorf("running = %v, launches = %d, want the backend not started", host.isRunning(unchosenPlugin), host.launcher.launches.Load())
	}
}

func TestAFileChangeDoesNotStartAPersistentBackendItsPluginAskedNotToKeep(t *testing.T) {
	recorder := &eventRecorder{}
	host := newUnchosenHost(t, recorder)

	host.emitFileChange(t)

	if got := recorder.getEvents(); len(got) != 0 || host.launcher.launches.Load() != 0 {
		t.Errorf("events = %v, launches = %d, want nothing started", got, host.launcher.launches.Load())
	}
}

func TestAWindowCallThatMustNotStartTheBackendIsAnsweredNotStarted(t *testing.T) {
	host := newUnchosenHost(t, nil)

	status, answer := host.callWindow(t, withoutStart())

	if status != http.StatusServiceUnavailable || !strings.Contains(answer, `"code":"`+servicebridge.NotStartedCode+`"`) {
		t.Errorf("the window was answered %d %s, want 503 with the code of a backend not started", status, answer)
	}
	if host.launcher.launches.Load() != 0 {
		t.Errorf("launches = %d, want 0", host.launcher.launches.Load())
	}
}

func TestACallOfTheServiceStartsAPersistentBackendItsPluginAskedNotToKeep(t *testing.T) {
	host := newUnchosenHost(t, nil)

	if _, err := host.Management.Activation.EnsureActive(t.Context(), unchosenPlugin, getTestHolder()); err != nil {
		t.Fatal(err)
	}

	if !host.isRunning(unchosenPlugin) || host.launcher.launches.Load() != 1 {
		t.Errorf("running = %v, launches = %d, want the backend started once", host.isRunning(unchosenPlugin), host.launcher.launches.Load())
	}
	if status, answer := host.callWindow(t, withoutStart()); strings.Contains(answer, servicebridge.NotStartedCode) {
		t.Errorf("a call that must not start the running backend was answered %d %s", status, answer)
	}
}

func TestABackendItsPluginAskedNotToKeepStopsAsIdleAfterItsCallDespiteCallsThatMustNotStartIt(t *testing.T) {
	host := newUnchosenHost(t, nil)
	holder := getTestHolder()
	endpoint, err := host.Management.Activation.EnsureActive(t.Context(), unchosenPlugin, holder)
	if err != nil {
		t.Fatal(err)
	}
	host.Management.Activation.Release(unchosenPlugin, endpoint.Token, holder)

	host.clock.Advance(supervision.IdleThreshold - 10*time.Second)
	if status, answer := host.callWindow(t, withoutStart()); status == http.StatusServiceUnavailable {
		t.Fatalf("the window was answered %d %s, want the running backend reached", status, answer)
	}
	wiretest.WaitUntil(t, "the window call to return its lease", func() bool {
		for _, one := range host.Supervision.RunningProcesses.ListProcesses() {
			if one.PluginID == unchosenPlugin && one.LeaseCount > 0 {
				return false
			}
		}
		return true
	})
	host.clock.Advance(11 * time.Second)
	evicted := host.Management.Teardown.EvictIdle(t.Context(), supervision.IdleThreshold, releaseGrace)

	if len(evicted) != 1 || evicted[0] != unchosenPlugin {
		t.Errorf("evicted %v, want the backend that is not kept", evicted)
	}
}

func TestABackendWithTheKeepFlagStaysRunningAndReceivesTheFileChanges(t *testing.T) {
	recorder := &eventRecorder{}
	host := newUnchosenHost(t, recorder)

	host.setKept(t, unchosenPlugin, true)

	host.waitForRunning(t, unchosenPlugin)
	host.clock.Advance(supervision.IdleThreshold + time.Second)
	if evicted := host.Management.Teardown.EvictIdle(t.Context(), supervision.IdleThreshold, releaseGrace); len(evicted) != 0 {
		t.Errorf("evicted %v, want the kept backend running", evicted)
	}
	host.emitFileChange(t)
	if got, want := recorder.getEvents(), []string{protocol.GetFilesChangedEvent("vault-1")}; !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestABackendItsPluginNoLongerKeepsLosesTheLeaseOfTheKeeper(t *testing.T) {
	host := newUnchosenHost(t, nil)
	host.setKept(t, unchosenPlugin, true)
	host.waitForRunning(t, unchosenPlugin)

	host.setKept(t, unchosenPlugin, false)

	wiretest.WaitUntil(t, "the lease of the keeper to be returned", func() bool {
		for _, one := range host.Supervision.RunningProcesses.ListProcesses() {
			for _, holder := range one.Holders {
				if holder.Who == plugindomain.WhoPersistent {
					return false
				}
			}
		}
		return true
	})
	host.clock.Advance(supervision.IdleThreshold + time.Second)
	if evicted := host.Management.Teardown.EvictIdle(t.Context(), supervision.IdleThreshold, releaseGrace); len(evicted) != 1 {
		t.Errorf("evicted %v, want the backend that is no longer kept", evicted)
	}
}

func TestACallThatMustNotStartABackendThatRequiresTheIdentityAnswersTheRequirement(t *testing.T) {
	host := newRequiringHost(t)

	_, _, err := host.Management.Activation.EnsureRunning(t.Context(), requiringPlugin, getTestHolder())

	var unavailable *plugindomain.UnavailableError
	if !errors.As(err, &unavailable) || unavailable.Reason != plugindomain.RequirementUnmet {
		t.Errorf("error = %v, want the identity requirement unmet", err)
	}
	if host.launcher.launches.Load() != 0 {
		t.Errorf("launches = %d, want 0", host.launcher.launches.Load())
	}
}

func TestAPluginThatAsksToKeepItsBackendWritesTheKeepFlag(t *testing.T) {
	host := newUnchosenHost(t, nil)
	writes := &tokenWrites{}
	host.Management.Settings.SetPersistHandler(writes.add)

	if err := host.Management.Settings.KeepProcess(unchosenPlugin, true); err != nil {
		t.Fatal(err)
	}
	if err := host.Management.Settings.KeepProcess(unchosenPlugin, false); err != nil {
		t.Fatal(err)
	}

	if got := writes.get(unchosenPlugin, "kept"); !slices.Equal(got, []any{true, false}) {
		t.Errorf("kept was written %v, want [true false]", got)
	}
}

func TestAPluginWhoseBackendIsNotPersistentCannotSetTheKeepFlag(t *testing.T) {
	host := newKeptHost(t)
	writes := &tokenWrites{}
	host.Management.Settings.SetPersistHandler(writes.add)

	err := host.Management.Settings.KeepProcess(demandPlugin, true)

	if !errors.Is(err, plugindomain.ErrNotPersistent) || len(writes.get(demandPlugin, "kept")) != 0 {
		t.Errorf("error = %v, writes = %v, want the plugin refused and nothing written", err, writes.get(demandPlugin, "kept"))
	}
}

func TestAPersistentBackendWithoutTheKeepFlagStartsWithTheApplicationAndStaysOnceItAsksToKeep(t *testing.T) {
	host := newUnansweredHost(t, nil)
	host.waitForRunning(t, unchosenPlugin)

	host.setKept(t, unchosenPlugin, true)

	host.clock.Advance(supervision.IdleThreshold + time.Second)
	if evicted := host.Management.Teardown.EvictIdle(t.Context(), supervision.IdleThreshold, releaseGrace); len(evicted) != 0 {
		t.Errorf("evicted %v, want the kept backend running", evicted)
	}
	if launches := host.launcher.launches.Load(); launches != 1 {
		t.Errorf("launches = %d, want 1", launches)
	}
}

func TestAPersistentBackendWithoutTheKeepFlagStopsAsIdleOnceItAsksNotToKeepAndIsNotStartedAgain(t *testing.T) {
	recorder := &eventRecorder{}
	host := newUnansweredHost(t, recorder)
	host.waitForRunning(t, unchosenPlugin)

	host.setKept(t, unchosenPlugin, false)

	host.clock.Advance(supervision.IdleThreshold + time.Second)
	if evicted := host.Management.Teardown.EvictIdle(t.Context(), supervision.IdleThreshold, releaseGrace); len(evicted) != 1 {
		t.Fatalf("evicted %v, want the backend that is not kept", evicted)
	}
	host.emitFileChange(t)
	if status, answer := host.callWindow(t, withoutStart()); status != http.StatusServiceUnavailable {
		t.Errorf("the window was answered %d %s, want the backend not started", status, answer)
	}
	if got := recorder.getEvents(); len(got) != 0 || host.launcher.launches.Load() != 1 {
		t.Errorf("events = %v, launches = %d, want the backend started once only", got, host.launcher.launches.Load())
	}
}
