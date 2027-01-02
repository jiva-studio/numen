package plugin

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

func newTestPluginSet(plugins ...manifest.DiscoveredPlugin) *PluginSet {
	set := NewPluginSet(PluginSetDeps{
		Mode: NewMode(), Values: NewSettingValues(), Supervisors: supervision.NewSupervisors(nil, nil),
	})
	set.replaceDiscovered(plugins, nil)
	return set
}

func TestDiscoveryRetainsOnlyPluginsAffectedByScanErrors(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "plugins")
	first := manifest.DiscoveredPlugin{Dir: filepath.Join(parent, "first"), Manifest: manifest.Manifest{ID: "first"}}
	second := manifest.DiscoveredPlugin{Dir: filepath.Join(root, "second"), Manifest: manifest.Manifest{ID: "second"}}
	third := manifest.DiscoveredPlugin{Dir: filepath.Join(root, "third"), Manifest: manifest.Manifest{ID: "third"}}
	set := newTestPluginSet(first, second, third)
	problems := []manifestjson.DiscoveryProblem{
		{Dir: parent, Err: errors.New("directory unavailable")},
		{Dir: second.Dir, Err: errors.New("manifest unavailable")},
	}
	stale := set.replaceDiscovered(nil, problems)
	if !slices.Equal(stale, []string{"third"}) || !slices.Equal(set.listIDs(), []string{"first", "second"}) {
		t.Fatalf("stale: %v, registered: %v", stale, set.listIDs())
	}
	stale = set.replaceDiscovered([]manifest.DiscoveredPlugin{first, second}, nil)
	if len(stale) != 0 {
		t.Fatalf("unchanged plugins restarted: %v", stale)
	}
	first.Manifest.Version = "2.0"
	stale = set.replaceDiscovered([]manifest.DiscoveredPlugin{first, second}, nil)
	if !slices.Equal(stale, []string{"first"}) {
		t.Fatalf("changed plugins: %v", stale)
	}
}

func TestDiscoveryResolvesTabConflictsInPluginIDOrder(t *testing.T) {
	set := newTestPluginSet()
	claim := manifest.Contributes{TabKinds: manifest.TabKinds{{Kind: "reader"}}}
	first := manifest.DiscoveredPlugin{Dir: "a", Manifest: manifest.Manifest{ID: "a", Contributes: claim}}
	second := manifest.DiscoveredPlugin{Dir: "b", Manifest: manifest.Manifest{ID: "b", Contributes: claim}}
	other := manifest.DiscoveredPlugin{Dir: "c", Manifest: manifest.Manifest{ID: "c"}}
	discovered := []manifest.DiscoveredPlugin{second, other, first}
	accepted, problems := set.refuseConflicts(discovered, nil)
	if len(accepted) != 2 || accepted[0].Manifest.ID != "c" || accepted[1].Manifest.ID != "a" {
		t.Fatalf("accepted: %+v", accepted)
	}
	if len(problems) != 1 || problems[0].Dir != second.Dir || discovered[0].Manifest.ID != "b" {
		t.Fatalf("problems: %v, input: %+v", problems, discovered)
	}
	if err := set.addBuiltIn(second, nil); err != nil {
		t.Fatal(err)
	}
	accepted, problems = set.refuseConflicts([]manifest.DiscoveredPlugin{first, other}, nil)
	if len(accepted) != 1 || accepted[0].Manifest.ID != "c" || len(problems) != 1 || problems[0].Dir != first.Dir {
		t.Fatalf("built-in conflict: accepted %+v, problems %v", accepted, problems)
	}
}

func TestDiscoveryProtectsBuiltInConnectionProviders(t *testing.T) {
	set := newTestPluginSet()
	provider := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "provider"}}
	provider.Manifest.Contributes.ConnectionTypes = manifest.ConnectionTypes{{ID: "account"}}
	if err := set.addBuiltIn(provider, nil); err != nil {
		t.Fatal(err)
	}
	replacement := manifest.DiscoveredPlugin{Dir: "external", Manifest: manifest.Manifest{ID: "provider"}}
	other := manifest.DiscoveredPlugin{Dir: "other", Manifest: manifest.Manifest{ID: "other"}}
	accepted, problems := set.refuseConflicts([]manifest.DiscoveredPlugin{replacement, other}, nil)
	if len(accepted) != 1 || accepted[0].Manifest.ID != "other" || len(problems) != 1 ||
		problems[0].Dir != replacement.Dir || !errors.Is(problems[0].Err, errProviderIDTaken) {
		t.Fatalf("accepted: %+v, problems: %v", accepted, problems)
	}
}

func TestPluginLaunchUsesTheDiskBackendUntilItDisappears(t *testing.T) {
	set := newTestPluginSet()
	builtIn := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader"}}
	serve := func(map[string]string) (http.Handler, error) { return http.NotFoundHandler(), nil }
	if err := set.addBuiltIn(builtIn, serve); err != nil {
		t.Fatal(err)
	}
	disk := manifest.DiscoveredPlugin{Dir: "reader", Manifest: manifest.Manifest{ID: "reader"}}
	disk.Manifest.Dependencies = manifest.Dependencies{{ID: "runtime", Kind: manifest.DependencyKindRuntime}}
	set.replaceDiscovered([]manifest.DiscoveredPlugin{disk}, nil)
	launch := set.getLaunch(disk)
	if launch.BuiltIn != nil || len(launch.Requirements) != 1 || launch.Requirements[0].PluginDir != disk.Dir {
		t.Fatalf("disk launch: %+v", launch)
	}
	stale := set.replaceDiscovered(nil, nil)
	restored, ok := set.getKnownPlugin("reader")
	if !ok || restored.Dir != builtIn.Dir || !slices.Equal(stale, []string{"reader"}) || set.isOnDisk("reader") {
		t.Fatalf("restored: %+v, present: %v, stale: %v", restored, ok, stale)
	}
	if set.getLaunch(restored).BuiltIn == nil || len(set.getRequirementIDs("reader")) != 0 {
		t.Fatal("the built-in backend did not replace the disk launch")
	}
}

func TestPluginDefaultsAndBackendAvailability(t *testing.T) {
	p := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{
		ID: "reader", Name: "Reader", Settings: manifest.Settings{{Key: settingEnabled, Default: false}},
	}}
	set := newTestPluginSet(p)
	if set.getName("reader") != "Reader" || set.isRegistered("missing") {
		t.Fatal("incorrect plugin registration")
	}
	if got := set.getPluginSettings("missing"); got == nil || len(got) != 0 {
		t.Errorf("missing plugin settings = %v, want an empty map", got)
	}
	if got := set.getRequirementIDs("missing"); got != nil {
		t.Errorf("missing requirements = %v, want nil", got)
	}
	v, release := set.getView()
	defer release()
	if v.isEnabled("reader") || v.isKept("reader") || v.hasBackend(p) {
		t.Error("the reader should be disabled, without a persistent lease or backend")
	}
	p.Manifest.Backend.Entrypoint = "reader"
	if !v.hasBackend(p) {
		t.Error("the disk backend was ignored")
	}
	set.values.replace("reader", settingKept, true)
	if !v.isKept("reader") {
		t.Error("the persistent setting was ignored")
	}
}

func TestSafeModeDisablesThePluginSet(t *testing.T) {
	set := newTestPluginSet(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader"}})
	mode := NewMode()
	set.mode = mode
	mode.setSafe(true)
	if got := set.listEnabledPlugins(); got != nil {
		t.Errorf("plugins in safe mode = %v, want nil", got)
	}
}

func TestRegistryReportsCollectionCapabilityAndTools(t *testing.T) {
	p := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Capabilities: []string{bridge.CapabilitySearchCollection}}}
	set := newTestPluginSet(p)
	reg := NewRegistry(RegistryDeps{Set: set, Mode: NewMode(), Supervisors: set.sups})
	callers := NewCallerManifests(nil, reg)
	if !callers.IsCollectionProvider("reader") || callers.IsCollectionProvider("missing") {
		t.Error("collection capability did not match the manifest")
	}
	if _, ok := reg.GetPluginStatus("missing"); ok || reg.IsEnabled("missing") {
		t.Error("an unknown plugin was listed as enabled")
	}
	if _, ok := reg.GetPluginSettingDeclarations("missing"); ok {
		t.Error("unknown plugin returned declarations")
	}
	if _, ok := reg.FindModelDependency("missing", "model"); ok {
		t.Error("unknown plugin returned a model")
	}
	if got := reg.listContributions(p.Manifest); len(got) != 1 || got[0].Kind != plugindomain.ContributionCapabilities {
		t.Errorf("contributions = %v, want one capability", got)
	}
	reg.getTools = func(string) []plugindomain.ContributionItem { return nil }
	if got := reg.listContributions(p.Manifest); len(got) != 1 || got[0].Kind != plugindomain.ContributionCapabilities {
		t.Errorf("empty tool list = %v, want only the capability", got)
	}
	reg.getTools = func(string) []plugindomain.ContributionItem { return []plugindomain.ContributionItem{{}} }
	if got := reg.listContributions(p.Manifest); len(got) != 2 || got[1].Kind != plugindomain.ContributionTools || len(got[1].Items) != 1 {
		t.Errorf("tool contributions = %v, want the capability and one tool", got)
	}
}

func TestRegistrySearchContinuesPastTheFirstPlugin(t *testing.T) {
	first := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "first"}}
	second := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "second", Capabilities: []string{bridge.CapabilitySearchCollection}}}
	second.Manifest.Contributes.NoteTypes = manifest.NoteTypes{{Type: "article", Chunks: new(false)}}
	set := newTestPluginSet(first, second)
	reg := NewRegistry(RegistryDeps{Set: set, Mode: NewMode(), Supervisors: set.sups})
	if p, err := reg.ResolveCapability(bridge.CapabilitySearchCollection); err != nil || p.Manifest.ID != "second" {
		t.Errorf("capability = %q, %v", p.Manifest.ID, err)
	}
	if profile, ok := reg.ResolveNoteProfile("article"); !ok || profile.HasChunks {
		t.Errorf("article profile = %+v, %t", profile, ok)
	}
}

func TestBuiltInRegistrationRejectsConflictingTabKinds(t *testing.T) {
	claim := manifest.Contributes{TabKinds: manifest.TabKinds{{Kind: "reader"}}}
	first := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "a", Contributes: claim}}
	second := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "b", Contributes: claim}}
	set := newTestPluginSet(first)
	if err := set.addBuiltIn(second, nil); err == nil {
		t.Fatal("the built-in plugin duplicated a tab kind")
	}
	if set.isRegistered("b") {
		t.Error("registered a conflicting plugin")
	}
}

func TestDiscoveryPreservesTheOriginalProblemList(t *testing.T) {
	claim := manifest.Contributes{TabKinds: manifest.TabKinds{{Kind: "reader"}}}
	first := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "a", Contributes: claim}}
	second := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "b", Contributes: claim}}
	set := newTestPluginSet()
	problems := make([]manifestjson.DiscoveryProblem, 1, 2)
	problems[0].Err = errors.New("unreadable manifest")
	_, got := set.refuseConflicts([]manifest.DiscoveredPlugin{first, second}, problems)
	if len(got) != 2 || problems[:2][1].Err != nil {
		t.Errorf("problems = %v, original backing array = %v", got, problems[:2])
	}
}
