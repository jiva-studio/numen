package load

import (
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

func TestExtractableAndSharedLeafRefusals(t *testing.T) {
	if got := GetSharedLeafRefusal("github.com/other/pkg"); got != "" {
		t.Errorf("third-party dep refused: %q", got)
	}
	if got := GetSharedLeafRefusal(SharedLibraries + "/note"); got != "" {
		t.Errorf("shared library dep refused: %q", got)
	}
	if got := GetSharedLeafRefusal(Module + "domain"); got == "" {
		t.Error("kernel dep was allowed for shared leaf")
	}

	pluginMod := NumenRoot + "plugins/example"
	for _, allowed := range []string{
		"github.com/other/pkg",
		pluginMod + "/backend",
		NumenRoot + "libs/plugin/sdk-go",
		SharedLibraries + "/result",
	} {
		if got := GetExtractableRefusal(pluginMod, allowed); got != "" {
			t.Errorf("GetExtractableRefusal(%q, %q) = %q, want empty", pluginMod, allowed, got)
		}
	}
	if got := GetExtractableRefusal(pluginMod, Module+"domain"); got == "" {
		t.Error("GetExtractableRefusal allowed kernel dep")
	}
}

func TestGetRequirementViolationsChecksRequiresAndReplaces(t *testing.T) {
	raw := `module github.com/jiva-studio/numen/plugins/example

go 1.26

require (
	github.com/other/pkg v1.0.0
	github.com/jiva-studio/numen/libs/core/kernel v0.0.0
)

replace (
	github.com/jiva-studio/numen/libs/shared/result => ../../libs/shared/result
	github.com/jiva-studio/numen/libs/core/kernel => ../../libs/core/kernel
	github.com/external/escape => ../../../../outside
	github.com/versioned/bad => github.com/jiva-studio/numen/libs/core/kernel v1.0.0
)
`
	file, err := modfile.Parse("go.mod", []byte(raw), nil)
	if err != nil {
		t.Fatal(err)
	}
	violations := GetRequirementViolations("plugins/example", file, func(dep string) string {
		return GetExtractableRefusal("github.com/jiva-studio/numen/plugins/example", dep)
	})
	if len(violations) != 4 {
		t.Fatalf("got %d violations %v, want 4", len(violations), violations)
	}
	joined := strings.Join(violations, "\n")
	for _, want := range []string{
		"requires github.com/jiva-studio/numen/libs/core/kernel",
		"builds github.com/jiva-studio/numen/libs/core/kernel from ../../libs/core/kernel",
		"outside the repository",
		"builds github.com/versioned/bad from github.com/jiva-studio/numen/libs/core/kernel",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("violations missing %q:\n%s", want, joined)
		}
	}
}

func TestGetPluginDependencyRefusalCoversEveryBranch(t *testing.T) {
	mod := NumenRoot + "plugins/demo"
	cases := []struct {
		dep       string
		wantMatch string
	}{
		{mod + "/sub", ""},
		{NumenRoot + "libs/plugin/sdk-go/server", ""},
		{NotesModule + "/domain", "notes library"},
		{Wire + "/gen/numen/v1", "wire type"},
		{SharedLibraries + "/rerank", ""},
		{"connectrpc.com/connect", "RPC library"},
		{"google.golang.org/protobuf/proto", "RPC library"},
		{"golang.org/x/sync/errgroup", ""},
		{NumenRoot + "plugins/other", "no other plugin"},
		{Module + "domain", "no package of the core"},
		{NumenRoot + "apps/desktop", "only the plugin SDK"},
	}
	for _, tc := range cases {
		got := GetPluginDependencyRefusal(mod, tc.dep)
		if tc.wantMatch == "" && got != "" {
			t.Errorf("dep %q refused: %q", tc.dep, got)
		}
		if tc.wantMatch != "" && !strings.Contains(got, tc.wantMatch) {
			t.Errorf("dep %q refusal = %q, want substring %q", tc.dep, got, tc.wantMatch)
		}
	}
}

func TestGetPluginModulesAndGetImports(t *testing.T) {
	root := t.TempDir()
	if _, err := GetPluginModules(root); err == nil {
		t.Error("GetPluginModules on empty dir returned nil error")
	}
	files := map[string]string{
		"plugins/alpha/go.mod":                "module alpha\n",
		"plugins/alpha/main.go":               "package alpha\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n",
		"plugins/alpha/empty.go":              "package alpha\n",
		"plugins/alpha/readme.txt":            "ignore\n",
		"plugins/alpha/node_modules/bad/x.go": "package bad\nimport \"os\"\n",
	}
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mods, err := GetPluginModules(root)
	if err != nil {
		t.Fatalf("GetPluginModules: %v", err)
	}
	wantMod := filepath.Join(root, "plugins", "alpha")
	if !slices.Equal(mods, []string{wantMod}) {
		t.Errorf("GetPluginModules() = %v, want [%s]", mods, wantMod)
	}

	imports, err := GetImports(wantMod)
	if err != nil {
		t.Fatalf("GetImports: %v", err)
	}
	mainPath := filepath.Join(wantMod, "main.go")
	if len(imports) != 1 || !slices.Equal(imports[mainPath], []string{"fmt", "strings"}) {
		t.Errorf("GetImports() = %v, want only %s -> [fmt strings]", imports, mainPath)
	}
	if _, err := GetImports(filepath.Join(root, "missing")); err == nil {
		t.Error("GetImports on missing dir returned nil error")
	}
}

func TestFindingsSortingAndFormatting(t *testing.T) {
	fset := token.NewFileSet()
	file := fset.AddFile("dir/sample.go", fset.Base(), 100)
	file.SetLines([]int{0, 10, 20})
	f1 := NewFinding(fset, file.Pos(12), "B")
	f2 := NewFinding(fset, file.Pos(12), "A")
	f3 := NewFinding(fset, file.Pos(2), "C")
	f4 := NewFinding(fset, file.Pos(12), "A")

	sorted := SortFindings([]Finding{f1, f2, f3, f4})
	want := []Finding{
		{Position: "dir/sample.go:1", Name: "C"},
		{Position: "dir/sample.go:2", Name: "A"},
		{Position: "dir/sample.go:2", Name: "B"},
	}
	if !slices.Equal(sorted, want) {
		t.Errorf("SortFindings() = %+v, want %+v", sorted, want)
	}

	formatted := FormatFindings(sorted)
	wantLines := []string{"sample.go:1 C", "sample.go:2 A", "sample.go:2 B"}
	if !slices.Equal(formatted, wantLines) {
		t.Errorf("FormatFindings() = %v, want %v", formatted, wantLines)
	}
}
