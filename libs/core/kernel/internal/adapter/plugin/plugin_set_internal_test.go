package plugin

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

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
