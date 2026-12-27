// Package depguardpatterns is the check `go/depguard-patterns`: the depguard rules of .golangci.yml, run by depguard
// itself, cover a package that no rule names.
package depguardpatterns

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// Every library but the SDK, a new one included, is denied the plugin SDK; the SDK, a plugin and an application
// are not.
func TestPluginSDKRuleCoversEveryLibrary(t *testing.T) {
	settings := readRootSettings(t)
	sdk := []string{load.SdkModule, load.SdkModule + "/contracts/acp"}
	libraries := append(listLibraryDirs(t), "libs/shared/newlibrary", "libs/core/newlibrary/adapter/one")
	for _, dir := range libraries {
		if dir == "libs/plugin/sdk-go" || strings.HasPrefix(dir, "libs/plugin/sdk-go/") {
			continue
		}
		assertRefused(t, settings, "plugin-sdk", "/repo/"+dir+"/probe.go", sdk)
	}
	for _, dir := range []string{"libs/plugin/sdk-go/host", "plugins/todos/backend/service", "apps/desktop/shell", "apps/newapp/app"} {
		assertNotRefused(t, settings, "plugin-sdk", "/repo/"+dir+"/probe.go", sdk)
	}
}

// Every application, a new one included, is driving: it imports no port.
func TestDrivingAdapterRuleCoversEveryApplication(t *testing.T) {
	settings := readRootSettings(t)
	for _, dir := range []string{"apps/desktop/shell", "apps/cli/cmd/numen", "apps/mobile/notes/core", "apps/newapp/app"} {
		assertRefused(t, settings, "driving-adapter", "/repo/"+dir+"/probe.go", []string{load.CoreImportPath + "/port/vaultport"})
		assertNotRefused(t, settings, "driving-adapter", "/repo/"+dir+"/probe.go", []string{load.CoreImportPath + "/usecase/vault"})
	}
}

// A use case, one of a new folder included, works on slash-separated vault paths and on the errors of the domain, so it
// imports no path/filepath and no io/fs. A test does.
func TestUseCaseRuleDeniesTheFileSystemOfTheMachine(t *testing.T) {
	settings := readRootSettings(t)
	denied := []string{"path/filepath", "io/fs"}
	for _, dir := range []string{"note", "newscenario/inner"} {
		file := "/repo/libs/core/kernel/usecase/" + dir + "/probe"
		assertRefused(t, settings, "usecase", file+".go", denied)
		assertNotRefused(t, settings, "usecase", file+".go", []string{"path", load.CoreImportPath + "/port/vaultport"})
		assertNotRefused(t, settings, "usecase", file+"_test.go", denied)
	}
}

// A domain package reaches nothing of the core but the domain, a new folder of the core included.
func TestDomainRuleDeniesEveryPackageOfTheCoreButTheDomain(t *testing.T) {
	settings := readRootSettings(t)
	for _, file := range []string{"/repo/libs/core/kernel/domain/vault/probe.go", "/repo/libs/shared/note/domain/probe.go"} {
		assertRefused(t, settings, "domain", file, []string{
			load.CoreImportPath + "/adapter/window", load.CoreImportPath + "/internal/adapterlib/wire",
			load.CoreImportPath + "/internal/commandrun", load.CoreImportPath + "/usecase/vault",
			load.CoreImportPath + "/port/vaultport", load.CoreImportPath + "/container",
			load.CoreImportPath + "/newlayer/one",
		})
		assertNotRefused(t, settings, "domain", file, []string{
			load.CoreImportPath + "/domain/vector", load.CoreImportPath + "/domain/newvalue", "net/url",
		})
	}
}

func listLibraryDirs(t *testing.T) []string {
	t.Helper()
	var dirs []string
	err := filepath.WalkDir(filepath.Join(load.RepoRootDir, "libs"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == "node_modules" {
			return fs.SkipDir
		}
		if entry.Name() != "go.mod" {
			return nil
		}
		rel, err := filepath.Rel(load.RepoRootDir, filepath.Dir(path))
		dirs = append(dirs, filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) < 10 {
		t.Fatalf("%d modules under libs: the rule is checked against nothing", len(dirs))
	}
	return dirs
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
