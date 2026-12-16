package appslayers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// plugins is the plugins module path. Plugins are independent and never linked into desktop binaries.
const plugins = "github.com/jiva-studio/numen/plugins"

// terminal is the binary the command line is served through.
const terminal = apps + "cli/cmd/numen"

func isLinked(deps []string, pkg string) bool {
	for _, dep := range deps {
		if dep == pkg || strings.HasPrefix(dep, pkg+"/") {
			return true
		}
	}
	return false
}

// listBinaries lists the commands of one application with what each is compiled from.
func listBinaries(t *testing.T, app string, patterns ...string) []byte {
	t.Helper()
	listing := exec.CommandContext(t.Context(), "go", append([]string{"list", "-json"}, patterns...)...)
	listing.Dir = filepath.Join(getAppsDir(), app)
	items, err := listing.Output()
	if err != nil {
		if ran, ok := errors.AsType[*exec.ExitError](err); ok {
			t.Fatalf("go list: %v: %s", err, ran.Stderr)
		}
		t.Fatalf("go list: %v", err)
	}
	return items
}

// Plugins are independent extension units. Nothing of the plugin surface is linked
// directly into the desktop binaries or the command line.
func TestNothingOfThePluginsIsLinkedIntoDesktopBinaries(t *testing.T) {
	items := append(listBinaries(t, "desktop", "./notes/cmd/...", "./cards/cmd/..."), listBinaries(t, "cli", "./cmd/...")...)

	var binaries []string
	decoder := json.NewDecoder(bytes.NewReader(items))
	for {
		var pkg struct {
			ImportPath string   `json:"ImportPath"`
			Deps       []string `json:"Deps"`
		}
		err := decoder.Decode(&pkg)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("go list: %v", err)
		}
		binaries = append(binaries, pkg.ImportPath)
		if isLinked(pkg.Deps, plugins) {
			t.Errorf("%s is compiled from %s: plugins must not be linked into desktop binaries",
				pkg.ImportPath, plugins)
		}
	}

	// A listing that did not find the terminal is a rule checked against
	// nothing, and it passes.
	if !slices.Contains(binaries, terminal) {
		t.Fatalf("go list found no %s among %v", terminal, binaries)
	}
}

// linking is the whole of the rule above, so it is tested directly. A rule that
// has never been observed to reject is an assumption.
func TestPluginsRule_RejectsPluginsDependency(t *testing.T) {
	deps := []string{
		core + "adapter/cli",
		core + "usecase/note",
	}
	for _, one := range []struct {
		name      string
		deps      []string
		pkg       string
		isRefused bool
	}{
		{"plugins outright", append(slices.Clone(deps), plugins), plugins, true},
		{"plugins subpackage", append(slices.Clone(deps), plugins+"/agents.mcp.server"), plugins, true},
		{"a package the plugins' name is a prefix of", deps, plugins, false},
		{"a listing of nothing", nil, plugins, false},
	} {
		t.Run(one.name, func(t *testing.T) {
			if isLinked(one.deps, one.pkg) != one.isRefused {
				t.Errorf("linking said %v, want %v", !one.isRefused, one.isRefused)
			}
		})
	}
}
