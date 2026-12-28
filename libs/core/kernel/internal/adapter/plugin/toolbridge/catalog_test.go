package toolbridge_test

import (
	"context"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/storage"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/toolbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

const (
	gardenPlugin  = "md.test.garden"
	orchardPlugin = "md.test.orchard"
	callerPlugin  = "md.test.caller"
)

// toolPlugin answers ListTools with its tools, or with listErr when it is set, and every call with the tool's name.
// onList, when set, runs while ListTools answers.
type toolPlugin struct {
	numenv1connect.UnimplementedPluginToolServiceHandler
	mu      sync.Mutex
	tools   []*v1.PluginTool
	listErr error
	onList  func()
	onCall  func()
}

func (p *toolPlugin) ListTools(
	context.Context, *connect.Request[v1.ListToolsRequest],
) (*connect.Response[v1.ListToolsResponse], error) {
	p.mu.Lock()
	tools, onList := p.tools, p.onList
	p.mu.Unlock()
	if onList != nil {
		onList()
	}
	if p.listErr != nil {
		return nil, connect.NewError(connect.CodeInternal, p.listErr)
	}
	return connect.NewResponse(&v1.ListToolsResponse{Tools: tools}), nil
}

func (p *toolPlugin) setTools(tools ...*v1.PluginTool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tools = tools
}

func (p *toolPlugin) setOnList(onList func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onList = onList
}

func (p *toolPlugin) CallTool(
	_ context.Context, req *connect.Request[v1.CallToolRequest],
) (*connect.Response[v1.CallToolResponse], error) {
	if p.onCall != nil {
		p.onCall()
	}
	return connect.NewResponse(&v1.CallToolResponse{Result: &v1.ToolResult{Text: req.Msg.GetName()}}), nil
}

// pluginHost serves each plugin from a test server and records every start, and apart the starts for a
// question.
type pluginHost struct {
	mu        sync.Mutex
	infos     []plugin.Info
	disabled  map[string]bool
	settings  map[string]string
	ports     map[string]int
	starts    []string
	questions []string
	holders   []plugin.Holder
}

func newPluginHost(t *testing.T, plugins map[string]*toolPlugin) *pluginHost {
	t.Helper()
	host := &pluginHost{disabled: map[string]bool{}, settings: map[string]string{}, ports: map[string]int{}}
	ids := slices.Sorted(maps.Keys(plugins))
	for _, id := range ids {
		mux := http.NewServeMux()
		mux.Handle(numenv1connect.NewPluginToolServiceHandler(plugins[id]))
		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)
		addr, isTCP := server.Listener.Addr().(*net.TCPAddr)
		if !isTCP {
			t.Fatalf("expected *net.TCPAddr, got %T", server.Listener.Addr())
		}
		host.ports[id] = addr.Port
		host.infos = append(host.infos, plugin.Info{
			ID: id, Version: "1.0.0", Capabilities: []string{"tools"}, Permissions: []string{"vault:read"},
		})
	}
	host.infos = append(host.infos, plugin.Info{ID: callerPlugin, Version: "1.0.0", Permissions: []string{"vault:read"}})
	return host
}

func (h *pluginHost) EnsureActive(_ context.Context, pluginID string, holder plugin.Holder) (transport.Endpoint, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.starts = append(h.starts, pluginID)
	h.holders = append(h.holders, holder)
	return transport.Endpoint{Host: "127.0.0.1", Port: h.ports[pluginID], Token: "t-" + pluginID}, nil
}

func (h *pluginHost) Release(string, string, plugin.Holder) {}

func (h *pluginHost) EnsureActiveForQuestion(ctx context.Context, pluginID string, holder plugin.Holder) (transport.Endpoint, error) {
	h.mu.Lock()
	h.questions = append(h.questions, pluginID)
	h.mu.Unlock()
	return h.EnsureActive(ctx, pluginID, holder)
}

func (h *pluginHost) ReleaseQuestion(string, string, plugin.Holder) {}

func (h *pluginHost) GetPluginInfos() []plugin.Info {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.infos)
}

func (h *pluginHost) IsEnabled(pluginID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return !h.disabled[pluginID]
}

// GetPluginConfigRevision names the configuration of the plugin by its version and its settings.
func (h *pluginHost) GetPluginConfigRevision(pluginID string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, info := range h.infos {
		if info.ID == pluginID {
			return info.Version + "/" + h.settings[pluginID]
		}
	}
	return ""
}

func (h *pluginHost) setSettings(pluginID, settings string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.settings[pluginID] = settings
}

func (h *pluginHost) setVersion(pluginID, version string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.infos {
		if h.infos[i].ID == pluginID {
			h.infos[i].Version = version
		}
	}
}

func (h *pluginHost) setPermissions(pluginID string, permissions ...string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.infos {
		if h.infos[i].ID == pluginID {
			h.infos[i].Permissions = permissions
		}
	}
}

func (h *pluginHost) disable(pluginID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.disabled[pluginID] = true
}

func (h *pluginHost) takeStarts() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	starts := h.starts
	h.starts = nil
	return starts
}

func (h *pluginHost) takeQuestions() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	questions := h.questions
	h.questions = nil
	return questions
}

func newTwoPlugins(t *testing.T) *pluginHost {
	t.Helper()
	return newPluginHost(t, map[string]*toolPlugin{
		gardenPlugin:  {tools: []*v1.PluginTool{{Name: "bed_list", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}},
		orchardPlugin: {tools: []*v1.PluginTool{{Name: "tree_count", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}},
	})
}

func getNames(tools []*v1.PluginTool) []string {
	names := make([]string, 0, len(tools))
	for _, one := range tools {
		names = append(names, one.GetName())
	}
	return names
}

func filesIn(t *testing.T, dir string) *storage.Storage {
	t.Helper()
	files := storage.New(func(err error) { t.Errorf("the storage reported %v", err) }, func(string) string { return "1.0.0" })
	files.SetStorageRoots(dir, "")
	return files
}

func TestTheFirstListingStartsEveryToolsPluginAndTheSecondNone(t *testing.T) {
	host := newTwoPlugins(t)
	catalog := newCatalog(host, filesIn(t, ""))

	if names := getNames(catalog.ListTools(t.Context(), callerPlugin)); !slices.Equal(names, []string{"bed_list", "tree_count"}) {
		t.Fatalf("the first listing gave %v", names)
	}
	if starts := host.takeStarts(); !slices.Equal(starts, []string{gardenPlugin, orchardPlugin}) {
		t.Fatalf("the first listing started %v", starts)
	}
	if names := getNames(catalog.ListTools(t.Context(), callerPlugin)); !slices.Equal(names, []string{"bed_list", "tree_count"}) {
		t.Fatalf("the second listing gave %v", names)
	}
	if starts := host.takeStarts(); len(starts) != 0 {
		t.Errorf("the second listing started %v", starts)
	}
}

func TestANewVersionOfAPluginIsListedAgain(t *testing.T) {
	host := newTwoPlugins(t)
	catalog := newCatalog(host, filesIn(t, ""))
	catalog.ListTools(t.Context(), callerPlugin)
	host.takeStarts()

	host.setVersion(orchardPlugin, "1.1.0")
	catalog.ListTools(t.Context(), callerPlugin)

	if starts := host.takeStarts(); !slices.Equal(starts, []string{orchardPlugin}) {
		t.Errorf("the listing after the update started %v", starts)
	}
}

func TestACallStartsOnlyThePluginOfTheTool(t *testing.T) {
	host := newTwoPlugins(t)
	catalog := newCatalog(host, filesIn(t, ""))
	catalog.ListTools(t.Context(), callerPlugin)
	host.takeStarts()

	res, err := catalog.CallTool(t.Context(), callerPlugin, &v1.CallToolRequest{Name: "tree_count"})
	if err != nil {
		t.Fatal(err)
	}

	if res.GetResult().GetText() != "tree_count" {
		t.Errorf("the call answered %v", res)
	}
	if starts := host.takeStarts(); !slices.Equal(starts, []string{orchardPlugin}) {
		t.Errorf("the call started %v", starts)
	}
}

func TestTheListingAsksThePluginsAQuestionAndACallUsesThePlugin(t *testing.T) {
	host := newTwoPlugins(t)
	catalog := newCatalog(host, filesIn(t, ""))

	catalog.ListTools(t.Context(), callerPlugin)
	if questions := host.takeQuestions(); !slices.Equal(questions, []string{gardenPlugin, orchardPlugin}) {
		t.Errorf("the listing asked %v a question", questions)
	}

	if _, err := catalog.CallTool(t.Context(), callerPlugin, &v1.CallToolRequest{Name: "tree_count"}); err != nil {
		t.Fatal(err)
	}
	if questions := host.takeQuestions(); len(questions) != 0 {
		t.Errorf("the call held %v for a question", questions)
	}
}

func TestADisabledPluginsToolsAreNotListed(t *testing.T) {
	host := newTwoPlugins(t)
	catalog := newCatalog(host, filesIn(t, ""))
	catalog.ListTools(t.Context(), callerPlugin)

	host.disable(gardenPlugin)

	if names := getNames(catalog.ListTools(t.Context(), callerPlugin)); !slices.Equal(names, []string{"tree_count"}) {
		t.Errorf("the listing after disabling gave %v", names)
	}
	res, err := catalog.CallTool(t.Context(), callerPlugin, &v1.CallToolRequest{Name: "bed_list"})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("a call to a tool of a disabled plugin answered %v", res)
	}
}

func TestTheListingsOnDiskServeANewCatalog(t *testing.T) {
	dir := t.TempDir()
	newCatalog(newTwoPlugins(t), filesIn(t, dir)).ListTools(t.Context(), callerPlugin)

	host := newTwoPlugins(t)
	names := getNames(newCatalog(host, filesIn(t, dir)).ListTools(t.Context(), callerPlugin))

	if !slices.Equal(names, []string{"bed_list", "tree_count"}) {
		t.Errorf("the new catalog lists %v", names)
	}
	if starts := host.takeStarts(); len(starts) != 0 {
		t.Errorf("the new catalog started %v", starts)
	}
}

func TestACallForAConnectionLeasesThePluginOfTheToolForTheConnection(t *testing.T) {
	host := newTwoPlugins(t)
	catalog := newCatalog(host, filesIn(t, ""))
	catalog.ListTools(t.Context(), callerPlugin)
	host.mu.Lock()
	host.holders = nil
	host.mu.Unlock()
	ctx := plugin.WithCaller(t.Context(), plugin.Caller{PluginID: callerPlugin, ConnectionID: "conn-keeper"})

	if _, err := catalog.CallTool(ctx, callerPlugin, &v1.CallToolRequest{Name: "tree_count", Arguments: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}

	host.mu.Lock()
	defer host.mu.Unlock()
	want := []plugin.Holder{{PluginID: callerPlugin, ConnectionID: "conn-keeper", Why: "lease.callTool", Params: map[string]string{"tool": "tree_count"}}}
	if !reflect.DeepEqual(host.holders, want) {
		t.Errorf("the call held the plugin for %+v, want %+v", host.holders, want)
	}
}

func TestAToolIsOfferedOnlyToACallerWithThePermissionsOfItsEffect(t *testing.T) {
	host := newPluginHost(t, map[string]*toolPlugin{gardenPlugin: {tools: []*v1.PluginTool{
		{Name: "bed_list", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY},
		{Name: "bed_plant", Effect: v1.ToolEffect_TOOL_EFFECT_READ_WRITE},
	}}})
	host.setPermissions(gardenPlugin, "vault:read", "vault:write")
	catalog := newCatalog(host, filesIn(t, ""))
	cases := []struct {
		permissions []string
		want        []string
	}{
		{permissions: []string{"vault:read"}, want: []string{"bed_list"}},
		{permissions: []string{"vault:write"}, want: nil},
		{permissions: []string{"vault:read", "vault:write"}, want: []string{"bed_list", "bed_plant"}},
	}
	for _, c := range cases {
		host.setPermissions(callerPlugin, c.permissions...)

		if names := getNames(catalog.ListTools(t.Context(), callerPlugin)); !slices.Equal(names, c.want) {
			t.Errorf("a caller with %v is offered %v, want %v", c.permissions, names, c.want)
		}
		res, err := catalog.CallTool(t.Context(), callerPlugin, &v1.CallToolRequest{Name: "bed_plant"})
		isOffered := slices.Contains(c.want, "bed_plant")
		if err != nil || isOffered != (res.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND) {
			t.Errorf("a caller with %v calling bed_plant was answered %v (%v)", c.permissions, res, err)
		}
	}
}

func TestChatListChecksPermissionsOnEveryCall(t *testing.T) {
	host := newPluginHost(t, map[string]*toolPlugin{gardenPlugin: {tools: []*v1.PluginTool{
		{Name: "chat_list", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY, Requires: []string{"vault:read"}},
	}}})
	catalog := newCatalog(host, filesIn(t, ""))
	call := &v1.CallToolRequest{Name: "chat_list", VaultId: "writing"}
	for _, permissions := range [][]string{{}, {"vault:read"}, {}} {
		host.setPermissions(callerPlugin, permissions...)
		allowed := slices.Contains(permissions, "vault:read")
		if names := getNames(catalog.ListTools(t.Context(), callerPlugin)); slices.Contains(names, "chat_list") != allowed {
			t.Fatalf("permissions %v, listed %v", permissions, names)
		}
		res, err := catalog.CallTool(t.Context(), callerPlugin, call)
		if err != nil || (res.GetResult() != nil) != allowed {
			t.Fatalf("permissions %v, returned %v, %v", permissions, res, err)
		}
	}
}

func TestToolCallWithholdsResultsWhenTheCallerLosesAccess(t *testing.T) {
	for name, revoke := range map[string]func(*pluginHost){
		"index permission": func(host *pluginHost) { host.setPermissions(callerPlugin, "vault:read") },
		"vault permission": func(host *pluginHost) { host.setPermissions(callerPlugin, "index:read") },
		"plugin disabled":  func(host *pluginHost) { host.disable(callerPlugin) },
	} {
		t.Run(name, func(t *testing.T) {
			tool := &toolPlugin{tools: []*v1.PluginTool{{
				Name: "library_search", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY, Requires: []string{"index:read"},
			}}}
			host := newPluginHost(t, map[string]*toolPlugin{gardenPlugin: tool})
			host.setPermissions(callerPlugin, "vault:read", "index:read")
			tool.onCall = func() { revoke(host) }
			catalog := newCatalog(host, filesIn(t, ""))
			catalog.ListTools(t.Context(), callerPlugin)
			host.takeStarts()
			res, err := catalog.CallTool(t.Context(), callerPlugin, &v1.CallToolRequest{Name: "library_search"})
			if err != nil || res.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND || res.GetResult() != nil {
				t.Fatalf("tool returned %v (%v), want an unknown tool without results", res, err)
			}
			if starts := host.takeStarts(); !slices.Equal(starts, []string{gardenPlugin}) {
				t.Fatalf("started %v, want one tool invocation", starts)
			}
		})
	}
}

func TestAPluginWithOnlyVaultWriteOffersNoTools(t *testing.T) {
	host := newPluginHost(t, map[string]*toolPlugin{gardenPlugin: {tools: []*v1.PluginTool{
		{Name: "bed_list", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY},
		{Name: "bed_plant", Effect: v1.ToolEffect_TOOL_EFFECT_READ_WRITE},
	}}})
	host.setPermissions(gardenPlugin, "vault:write")
	host.setPermissions(callerPlugin, "vault:read", "vault:write")

	if names := getNames(newCatalog(host, filesIn(t, "")).ListTools(t.Context(), callerPlugin)); len(names) != 0 {
		t.Errorf("a plugin with only vault:write offers %v", names)
	}
}

func TestAListingOfAnotherCatalogRevisionIsAskedAgain(t *testing.T) {
	dir := t.TempDir()
	newCatalog(newTwoPlugins(t), filesIn(t, dir)).ListTools(t.Context(), callerPlugin)

	host := newTwoPlugins(t)
	names := getNames(newCatalogOf(host, filesIn(t, dir), "r2").ListTools(t.Context(), callerPlugin))

	if !slices.Equal(names, []string{"bed_list", "tree_count"}) {
		t.Errorf("the catalog lists %v", names)
	}
	if starts := host.takeStarts(); len(starts) != 2 {
		t.Errorf("the catalog of another revision started %v, want both plugins", starts)
	}
}

func TestTheListingsAreAskedAgainWhenTheRevisionOfTheRunningCatalogChanges(t *testing.T) {
	host := newTwoPlugins(t)
	revision := "r1"
	catalog := toolbridge.NewCatalog(host, host, toolbridge.Listings{Configs: host, Files: filesIn(t, t.TempDir()), Revision: func() string { return revision }}, testsupport.NewClock(), io.Discard)
	catalog.ListTools(t.Context(), callerPlugin)
	host.takeStarts()

	catalog.ListTools(t.Context(), callerPlugin)
	if starts := host.takeStarts(); len(starts) != 0 {
		t.Errorf("an unchanged revision started %v", starts)
	}
	revision = "r2"
	catalog.ListTools(t.Context(), callerPlugin)
	if starts := host.takeStarts(); len(starts) != 2 {
		t.Errorf("a changed revision started %v, want both plugins", starts)
	}
}

func TestToolListingFile(t *testing.T) {
	files := filesIn(t, t.TempDir())
	files.WriteToolListing(gardenPlugin, []byte(`{"version":"1.0.0+","listing":{"tools":[{"name":"water","effect":"TOOL_EFFECT_READ_ONLY"}]}}`))

	kept := toolbridge.ListKeptTools(files, gardenPlugin)

	if len(kept) != 1 || kept[0].GetName() != "water" {
		t.Errorf("kept tools = %v", kept)
	}
	if got := toolbridge.ListKeptTools(files, orchardPlugin); got != nil {
		t.Errorf("tools of a plugin that listed none = %v", got)
	}
}

func TestListItems_Labels(t *testing.T) {
	files := filesIn(t, t.TempDir())
	files.WriteToolListing(gardenPlugin, []byte(`{"version":"1.0.0+","listing":{"tools":[{"name":"water","title":"Water the beds"},{"name":"weed"}]}}`))

	items := toolbridge.ListKeptItems(files)(gardenPlugin)

	want := []plugin.ContributionItem{{Text: "Water the beds", Detail: "water"}, {Text: "weed", Detail: "weed"}}
	if !slices.Equal(items, want) {
		t.Errorf("items = %v, want %v", items, want)
	}
	if got := toolbridge.ListKeptItems(files)(orchardPlugin); len(got) != 0 {
		t.Errorf("items of a plugin that listed none = %v", got)
	}
}

func TestAToolNameOfTwoPluginsIsListedAndCalledOnlyFromThePluginOfTheFirstID(t *testing.T) {
	host := newPluginHost(t, map[string]*toolPlugin{
		orchardPlugin: {tools: []*v1.PluginTool{{Name: "harvest_create", Title: "Harvest of the orchard", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}},
		gardenPlugin:  {tools: []*v1.PluginTool{{Name: "harvest_create", Title: "Harvest of the garden", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}},
	})
	catalog := newCatalog(host, filesIn(t, ""))

	listed := catalog.ListTools(t.Context(), callerPlugin)
	host.takeStarts()
	_, err := catalog.CallTool(t.Context(), callerPlugin, &v1.CallToolRequest{Name: "harvest_create"})

	if len(listed) != 1 || listed[0].GetTitle() != "Harvest of the garden" {
		t.Errorf("the listing gave %v, want the one tool of the garden", listed)
	}
	if starts := host.takeStarts(); err != nil || !slices.Equal(starts, []string{gardenPlugin}) {
		t.Errorf("the call started %v (%v), want the garden", starts, err)
	}
}

func TestASettingsChangeOfOnePluginListsOnlyThatPluginAgain(t *testing.T) {
	host := newTwoPlugins(t)
	catalog := newCatalog(host, filesIn(t, ""))
	catalog.ListTools(t.Context(), callerPlugin)
	host.takeStarts()

	host.setSettings(orchardPlugin, `{"rows":"12"}`)
	catalog.ListTools(t.Context(), callerPlugin)

	if starts := host.takeStarts(); !slices.Equal(starts, []string{orchardPlugin}) {
		t.Errorf("the listing after the settings change started %v, want the orchard", starts)
	}
}

func TestAListingDuringWhichTheSettingsChangedIsAskedAgain(t *testing.T) {
	orchard := &toolPlugin{tools: []*v1.PluginTool{{Name: "tree_count", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}}
	host := newPluginHost(t, map[string]*toolPlugin{orchardPlugin: orchard})
	orchard.setOnList(func() { host.setSettings(orchardPlugin, `{"rows":"12"}`) })
	catalog := newCatalog(host, filesIn(t, ""))
	catalog.ListTools(t.Context(), callerPlugin)
	host.takeStarts()
	orchard.setOnList(nil)

	catalog.ListTools(t.Context(), callerPlugin)
	if starts := host.takeStarts(); !slices.Equal(starts, []string{orchardPlugin}) {
		t.Errorf("the listing after a change during the first started %v, want the orchard", starts)
	}
	catalog.ListTools(t.Context(), callerPlugin)
	if starts := host.takeStarts(); len(starts) != 0 {
		t.Errorf("the listing under unchanged settings started %v", starts)
	}
}

func TestTheTranscriptionToolOfComputeReplacesTheLocalOneWhileItIsChosen(t *testing.T) {
	const (
		computePlugin       = "md.numen.compute"
		transcriptionPlugin = "md.numen.engines.transcription"
	)
	compute := &toolPlugin{}
	host := newPluginHost(t, map[string]*toolPlugin{
		computePlugin: compute,
		transcriptionPlugin: {tools: []*v1.PluginTool{
			{Name: "transcript_create", Title: "Transcribe on this device", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY},
		}},
	})
	catalog := newCatalog(host, filesIn(t, ""))

	listed := catalog.ListTools(t.Context(), callerPlugin)
	host.takeStarts()
	if _, err := catalog.CallTool(t.Context(), callerPlugin, &v1.CallToolRequest{Name: "transcript_create"}); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].GetTitle() != "Transcribe on this device" {
		t.Errorf("with another provider chosen the listing gave %v, want the tool of the device", listed)
	}
	if starts := host.takeStarts(); !slices.Equal(starts, []string{transcriptionPlugin}) {
		t.Errorf("with another provider chosen the call started %v, want Audio Transcription", starts)
	}

	compute.setTools(&v1.PluginTool{Name: "transcript_create", Title: "Transcribe with Numen Compute", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY})
	host.setSettings(computePlugin, `{"app.speech.provider":"md.numen.compute"}`)

	listed = catalog.ListTools(t.Context(), callerPlugin)
	host.takeStarts()
	if _, err := catalog.CallTool(t.Context(), callerPlugin, &v1.CallToolRequest{Name: "transcript_create"}); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].GetTitle() != "Transcribe with Numen Compute" {
		t.Errorf("with Numen Compute chosen the listing gave %v, want the tool of Numen Compute", listed)
	}
	if starts := host.takeStarts(); !slices.Equal(starts, []string{computePlugin}) {
		t.Errorf("with Numen Compute chosen the call started %v, want Numen Compute", starts)
	}
}
