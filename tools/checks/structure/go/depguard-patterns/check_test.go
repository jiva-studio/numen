// Package depguardpatterns is the check `go/depguard-patterns`: the depguard rules of .golangci.yml, run by depguard
// itself, cover a package that no rule names.
package depguardpatterns

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/OpenPeeDeeP/depguard/v2"
	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

const catalogModule = load.NumenRoot + "libs/plugin/catalog"

// A new package of a kind a rule guards is denied without an edit of the rule, and the packages the rule lets
// through stay allowed.
func TestPluginAdapterRuleDeniesEveryOtherAdapter(t *testing.T) {
	settings := readRootSettings(t)
	file := "/repo/libs/core/kernel/internal/adapter/plugin/lifecycle/probe.go"
	denied := []string{load.CoreImportPath + "/adapter/newadapter", load.CoreImportPath + "/internal/adapter/newadapter"}
	for _, name := range listDirNames(t, "../adapter") {
		if name != "plugin" {
			denied = append(denied, load.CoreImportPath+"/adapter/"+name)
		}
	}
	for _, name := range listDirNames(t, "../internal/adapter") {
		if name != "plugin" {
			denied = append(denied, load.CoreImportPath+"/internal/adapter/"+name)
		}
	}
	assertRefused(t, settings, "plugin-adapter-isolation", file, denied)
	assertNotRefused(t, settings, "plugin-adapter-isolation", file, []string{
		load.CoreImportPath + "/internal/adapter/plugin",
		load.CoreImportPath + "/internal/adapter/plugin/bridge",
		load.CoreImportPath + "/adapter/plugin/hostvault",
		load.CoreImportPath + "/internal/adapterlib/wire",
		load.CoreImportPath + "/usecase/vault",
	})
}

// A new package of internal/adapter/ or of the index adapter is driven: it imports no use case and no composition root.
func TestDrivenAdapterRuleCoversANewPackage(t *testing.T) {
	settings := readRootSettings(t)
	for _, dir := range []string{"internal/adapter/newadapter", "internal/adapter/plugin/newpart", "adapter/index/newindex"} {
		file := "/repo/libs/core/kernel/" + dir + "/probe.go"
		assertRefused(t, settings, "driven-adapter", file, []string{load.CoreImportPath + "/usecase/vault", load.CoreImportPath + "/container"})
		assertNotRefused(t, settings, "driven-adapter", file, []string{load.CoreImportPath + "/port/vaultport"})
	}
}

func TestCatalogAdapterRuleDeniesEveryOtherAdapter(t *testing.T) {
	settings := readRootSettings(t)
	adapters := []string{"localsource", "indexsource", "packagecache", "snapshotcache", "newsource"}
	for _, from := range adapters {
		file := "/repo/libs/plugin/catalog/" + from + "/probe.go"
		var denied []string
		for _, to := range adapters {
			if to != from {
				denied = append(denied, catalogModule+"/"+to)
			}
		}
		assertRefused(t, settings, "plugin-catalog-adapter", file, append(denied, catalogModule+"/catalogtest"))
		assertNotRefused(t, settings, "plugin-catalog-adapter", file, []string{
			catalogModule + "/catalog", catalogModule + "/manifest", catalogModule + "/manifestjson",
			catalogModule + "/semver", catalogModule + "/searchfunction", catalogModule + "/when",
		})
	}
}

func TestCatalogFormatRuleDeniesTheServiceAndEveryAdapter(t *testing.T) {
	settings := readRootSettings(t)
	file := "/repo/libs/plugin/catalog/manifestjson/probe.go"
	assertRefused(t, settings, "plugin-catalog-format", file, []string{
		catalogModule + "/catalog", catalogModule + "/localsource", catalogModule + "/indexsource",
		catalogModule + "/packagecache", catalogModule + "/snapshotcache", catalogModule + "/newsource",
	})
	assertNotRefused(t, settings, "plugin-catalog-format", file, []string{
		catalogModule + "/manifest", catalogModule + "/semver", catalogModule + "/searchfunction",
	})
}

func readRootSettings(t *testing.T) depguard.LinterSettings {
	t.Helper()
	settings, err := load.ReadDepguardSettings(filepath.Join(load.RepoRootDir, ".golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func assertRefused(t *testing.T, settings depguard.LinterSettings, rule, file string, imports []string) {
	t.Helper()
	found := listRefusals(t, settings, file, imports)
	for _, one := range imports {
		if !slices.Contains(found, rule+" "+one) {
			t.Errorf("%s lets %s import %s", rule, file, one)
		}
	}
}

func assertNotRefused(t *testing.T, settings depguard.LinterSettings, rule, file string, imports []string) {
	t.Helper()
	found := listRefusals(t, settings, file, imports)
	for _, one := range imports {
		if slices.Contains(found, rule+" "+one) {
			t.Errorf("%s refuses %s the import of %s", rule, file, one)
		}
	}
}

func listRefusals(t *testing.T, settings depguard.LinterSettings, file string, imports []string) []string {
	t.Helper()
	found, err := load.ListDepguardRefusals(settings, file, imports)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func listDirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	if len(names) == 0 {
		t.Fatalf("%s holds no package: the rule is checked against nothing", dir)
	}
	return names
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
