package core

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audioinput"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audiosession"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	audiousecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/audio"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	accountapi "github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	computeapi "github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	syncapi "github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
)

const lifecycleService = "md.numen.test"

type noRequest struct{}

type noAnswer struct{}

// answeringPlugin is a linked plugin whose service answers Suspend and Resume, and records what it was asked.
type answeringPlugin struct {
	mu     sync.Mutex
	called []string
}

func (p *answeringPlugin) getCallNames() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.called)
}

func (p *answeringPlugin) mount(failure error) func(*server.Server) error {
	return func(s *server.Server) error {
		service := s.NewAPI(lifecycleService)
		for _, method := range []string{"Suspend", "Resume"} {
			server.Handle(service, method, func(context.Context, noRequest) (noAnswer, error) {
				p.mu.Lock()
				defer p.mu.Unlock()
				p.called = append(p.called, method)
				return noAnswer{}, failure
			})
		}
		return service.Err()
	}
}

func newLifecycleCall(t *testing.T, plugin *answeringPlugin, failure error) lifecycleCall {
	t.Helper()
	handler, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: "plugin-token"}, plugin.mount(failure))
	if err != nil {
		t.Fatal(err)
	}
	return lifecycleCall{handler: handler, service: lifecycleService, token: "plugin-token"}
}

func newAudioInput() *audioinput.Input {
	sessions := audiosession.New()
	return audioinput.NewInput(audiousecase.NewSessions(sessions, sessions))
}

func newRunningWith(calls ...lifecycleCall) *Core {
	return &Core{running: &runningCore{lifecycles: calls, audio: newAudioInput()}}
}

func TestSuspendAndResumeOfACoreThatIsNotRunningDoNothing(t *testing.T) {
	core := NewCore()
	if err := core.Suspend(); err != nil {
		t.Errorf("Suspend: %v", err)
	}
	if err := core.Resume(); err != nil {
		t.Errorf("Resume: %v", err)
	}
}

func TestSuspendAndResumeAskEveryPluginThatFollowsTheScreen(t *testing.T) {
	first, second := &answeringPlugin{}, &answeringPlugin{}
	core := newRunningWith(newLifecycleCall(t, first, nil), newLifecycleCall(t, second, nil))

	if err := core.Suspend(); err != nil {
		t.Fatal(err)
	}
	if err := core.Resume(); err != nil {
		t.Fatal(err)
	}

	for _, plugin := range []*answeringPlugin{first, second} {
		if got := plugin.getCallNames(); !slices.Equal(got, []string{"Suspend", "Resume"}) {
			t.Errorf("a plugin was asked %v, want Suspend and then Resume", got)
		}
	}
}

func TestSuspendReturnsTheFailureOfAPluginAndStillAsksTheOthers(t *testing.T) {
	broken, other := &answeringPlugin{}, &answeringPlugin{}
	core := newRunningWith(newLifecycleCall(t, broken, errors.New("the server is away")), newLifecycleCall(t, other, nil))

	err := core.Suspend()

	if err == nil || !strings.Contains(err.Error(), lifecycleService) {
		t.Errorf("got %v, want the failure to name the service", err)
	}
	if got := other.getCallNames(); !slices.Equal(got, []string{"Suspend"}) {
		t.Errorf("the plugin after the broken one was asked %v, want Suspend", got)
	}
}

func TestAPluginThatDoesNotKnowTheTokenIsNotAsked(t *testing.T) {
	plugin := &answeringPlugin{}
	call := newLifecycleCall(t, plugin, nil)
	call.token = "another-token"

	if err := newRunningWith(call).Suspend(); err == nil {
		t.Error("got nil, want the refusal of the plugin")
	}
	if got := plugin.getCallNames(); len(got) != 0 {
		t.Errorf("a call with a wrong token reached the plugin: %v", got)
	}
}

type memoryKeys struct{ keys map[string]string }

func (m memoryKeys) Get(name string) (string, error) { return m.keys[name], nil }

func (m memoryKeys) Has(name string) bool {
	_, isThere := m.keys[name]
	return isThere
}

func (m memoryKeys) Set(name, value string) error {
	m.keys[name] = value
	return nil
}

func (m memoryKeys) Delete(name string) error {
	delete(m.keys, name)
	return nil
}

func TestACoreWithoutAKeyVaultHasNoKeyStore(t *testing.T) {
	if NewCore().getKeyStore() != nil {
		t.Error("a core with no key vault has a key store")
	}
}

func TestTheKeyStoreOfACoreKeepsKeysInTheVaultThePlatformGave(t *testing.T) {
	core := NewCore()
	keys := memoryKeys{keys: map[string]string{}}
	core.SetKeyVault(keys)

	store := core.getKeyStore()
	if store == nil {
		t.Fatal("a core with a key vault has no key store")
	}
	if err := store.SetKey(t.Context(), "identity", "secret"); err != nil {
		t.Fatal(err)
	}
	if keys.keys["identity"] != "secret" {
		t.Errorf("the platform vault holds %v, want the key the store was given", keys.keys)
	}
}

func TestSuspendSetsLifecycleTimeoutDeadlineOnPluginContext(t *testing.T) {
	clock := container.GetClock(container.NewResources())
	var gotRemaining time.Duration
	var hasDeadline bool
	handler, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: "plugin-token"}, func(s *server.Server) error {
		service := s.NewAPI(lifecycleService)
		server.Handle(service, "Suspend", func(ctx context.Context, _ noRequest) (noAnswer, error) {
			if deadline, ok := ctx.Deadline(); ok {
				hasDeadline = true
				gotRemaining = deadline.Sub(clock.Now())
			}
			return noAnswer{}, nil
		})
		return service.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	core := newRunningWith(lifecycleCall{handler: handler, service: lifecycleService, token: "plugin-token"})

	if err := core.Suspend(); err != nil {
		t.Fatal(err)
	}
	if !hasDeadline {
		t.Fatal("Suspend did not set a deadline on the plugin call context")
	}
	if gotRemaining <= 24*time.Second || gotRemaining > 25*time.Second {
		t.Errorf("Suspend deadline remaining = %v, want in (24s, 25s]", gotRemaining)
	}
}

func TestLifecycleCallSendReturnsErrorOnInvalidServiceURL(t *testing.T) {
	call := lifecycleCall{service: "bad\x7fservice"}
	if err := call.send(t.Context(), "Suspend"); err == nil {
		t.Error("send() with control character in service returned nil, want URL parse error")
	}
}

func TestLifecycleCallSendSetsJSONContentTypeHeader(t *testing.T) {
	var gotContentType string
	call := lifecycleCall{
		service: lifecycleService,
		token:   "tok",
		handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotContentType = r.Header.Get("Content-Type")
			w.WriteHeader(http.StatusOK)
		}),
	}
	if err := call.send(t.Context(), "Suspend"); err != nil {
		t.Fatal(err)
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotContentType)
	}
}

func TestCollectLifecycles_WiresDeclaredLifecycleServices(t *testing.T) {
	plugin := &answeringPlugin{}
	handler, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: "plugin-token"}, plugin.mount(nil))
	if err != nil {
		t.Fatal(err)
	}
	calls := collectLifecycles([]string{lifecycleService}, handler, "plugin-token")
	if len(calls) != 1 || calls[0].service != lifecycleService {
		t.Fatalf("collectLifecycles() = %+v, want one call for %s", calls, lifecycleService)
	}
	core := newRunningWith(calls...)
	if err := core.Suspend(); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	if err := core.Resume(); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if got := plugin.getCallNames(); !slices.Equal(got, []string{"Suspend", "Resume"}) {
		t.Errorf("plugin calls = %v, want [Suspend Resume]", got)
	}
}

func TestStart_WiresPluginLifecyclesForSuspendAndResume(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())

	core.mu.Lock()
	lifecycles := core.running.lifecycles
	core.mu.Unlock()
	if len(lifecycles) != 1 || lifecycles[0].service != syncapi.Service {
		t.Fatalf("running.lifecycles = %+v, want one call for %s", lifecycles, syncapi.Service)
	}

	// Without an identity the sync plugin does not start, so it has nothing to suspend or resume.
	for name, call := range map[string]func() error{"Suspend": core.Suspend, "Resume": core.Resume} {
		if err := call(); err != nil {
			t.Errorf("%s() with no identity = %v, want nil", name, err)
		}
	}
}

func TestGetServiceName_ReturnsTheServiceOfThePlugin(t *testing.T) {
	want := map[string]string{
		"sync": syncapi.Service, "account": accountapi.Service, "compute": computeapi.Service,
		"chatHistory": chatapi.Service, "camera": "",
	}
	for plugin, service := range want {
		if got := NewCore().GetServiceName(plugin); got != service {
			t.Errorf("GetServiceName(%q) = %q, want %q", plugin, got, service)
		}
	}
}

func TestStart_WithIdentityDeliversSuspendAndResumeToSyncPlugin(t *testing.T) {
	core := NewCore()
	core.SetKeyVault(memoryKeys{keys: map[string]string{"identity": "record"}})
	startIn(t, core, t.TempDir())

	answered := map[string]int{}
	core.mu.Lock()
	lifecycle := &core.running.lifecycles[0]
	handler := lifecycle.handler
	lifecycle.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, answer := r.URL.Path, httptest.NewRecorder()
		handler.ServeHTTP(answer, r)
		answered[path] = answer.Code
		w.WriteHeader(answer.Code)
		if _, err := w.Write(answer.Body.Bytes()); err != nil {
			t.Error(err)
		}
	})
	core.mu.Unlock()

	if err := core.Suspend(); err != nil {
		t.Fatalf("Suspend() with stored identity = %v, want nil", err)
	}
	if err := core.Resume(); err != nil {
		t.Fatalf("Resume() with stored identity = %v, want nil", err)
	}

	// A plugin that does not run answers with another status, which Suspend and Resume report as no error.
	want := map[string]int{"/" + syncapi.Service + "/Suspend": http.StatusOK, "/" + syncapi.Service + "/Resume": http.StatusOK}
	if !maps.Equal(answered, want) {
		t.Errorf("the sync plugin answered %v, want %v", answered, want)
	}
}

func TestTheSyncPluginKeepsItsFilesInTheFolderOfTheCore(t *testing.T) {
	core := NewCore()
	core.SetKeyVault(memoryKeys{keys: map[string]string{"identity": "record"}})
	dir := t.TempDir()
	startIn(t, core, dir)

	if err := core.Resume(); err != nil {
		t.Fatalf("Resume() with stored identity = %v, want nil", err)
	}
	for _, root := range []string{"plugin-cache", "plugin-data"} {
		if info, err := os.Stat(filepath.Join(dir, root, "plugins")); err != nil || !info.IsDir() {
			t.Errorf("the plugin folders under %s: %v, want a folder", root, err)
		}
	}
}
