package wiringpackage

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// The rule rejects a package that imports a use case and a driven adapter, and accepts a driving adapter,
// a driven adapter, a package that imports one of the two, a package that imports two use cases of which
// one implements a port, and the exempt composition root.
func TestWiringPackageRule_RejectsAPackageThatBuildsUseCasesFromDrivenAdapters(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"port/noteport/noteport.go": "package noteport\n\ntype Notes interface{ Read() string }\n",
		"usecase/find/find.go": `package find

import "fixture/port/noteport"

type Find struct{ notes noteport.Notes }

func New(notes noteport.Notes) *Find { return &Find{notes: notes} }
`,
		"adapter/store/store.go": "package store\n\ntype Store struct{}\n\nfunc (*Store) Read() string { return \"\" }\n",
		"container/container.go": `package container

import (
	"fixture/adapter/store"
	"fixture/usecase/find"
)

func New() *find.Find { return find.New(&store.Store{}) }
`,
		"internal/hub/hub.go": `package hub

import (
	"fixture/adapter/store"
	"fixture/usecase/find"
)

func Build() *find.Find { return find.New(&store.Store{}) }
`,
		"adapter/driving/driving.go": `package driving

import "fixture/usecase/find"

func Run(f *find.Find) {}
`,
		"usecase/read/read.go": "package read\n\ntype Read struct{}\n\nfunc (Read) Read() string { return \"\" }\n",
		"internal/pair/pair.go": `package pair

import (
	"fixture/usecase/find"
	"fixture/usecase/read"
)

func Build() *find.Find { return find.New(read.Read{}) }
`,
		"internal/stores/stores.go": `package stores

import "fixture/adapter/store"

func Open() *store.Store { return &store.Store{} }
`,
	})
	found, exempted := getWiringPackages(load.LoadFixture(t, dir), "fixture", func(path string) bool { return path == "fixture/container" })
	want := []string{"hub.go:1 fixture/internal/hub"}
	if got := load.FormatFindings(found); !slices.Equal(got, want) || exempted != 1 {
		t.Errorf("the rule rejects %v with %d exempt, want %v with 1", got, exempted, want)
	}
}

// A port that a use case package declares and holds counts: an adapter that implements it is driven.
func TestWiringPackageRule_ReadsAPortADeclaredByAUseCase(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"usecase/find/find.go": `package find

type Cache interface{ Get() string }

type Find struct{ cache Cache }

func New(c Cache) *Find { return &Find{cache: c} }
`,
		"adapter/blob/blob.go": "package blob\n\ntype Blob struct{}\n\nfunc (Blob) Get() string { return \"\" }\n",
		"internal/hub/hub.go": `package hub

import (
	"fixture/adapter/blob"
	"fixture/usecase/find"
)

func Build() *find.Find { return find.New(blob.Blob{}) }
`,
	})
	found, _ := getWiringPackages(load.LoadFixture(t, dir), "fixture", func(string) bool { return false })
	if got, want := load.FormatFindings(found), []string{"hub.go:1 fixture/internal/hub"}; !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}

func TestCompositionRootRule_ExemptsTheContainerAndTheApplicationRoots(t *testing.T) {
	for _, tc := range []struct {
		path     string
		isExempt bool
	}{
		{load.CoreImportPath + "/container", true},
		{load.CoreImportPath + "/container/vault", true},
		{load.NumenRoot + "apps/desktop/notes/cmd/numen-notes", true},
		{load.NumenRoot + "apps/desktop/notes/app", true},
		{load.NumenRoot + "apps/desktop/cards/cmd/numen-cards", true},
		{load.NumenRoot + "apps/mobile/app/sub", true},
		{load.NumenRoot + "apps/mobile/notes/cmd/dev", true},
		{load.NumenRoot + "apps/mobile/notes/core", false},
		{load.NumenRoot + "libs/core/platform", false},
		{load.CoreImportPath + "/internal/adapterlib/wire", false},
		{load.CoreImportPath + "/adapter/window/editor", false},
		{load.NumenRoot + "apps/desktop/application", false},
		{load.NumenRoot + "apps/desktop/notes/application", false},
	} {
		if got := isCompositionRoot(tc.path); got != tc.isExempt {
			t.Errorf("%s is exempt: %v, want %v", tc.path, got, tc.isExempt)
		}
	}
}

// A new application is checked without an edit of the rule: every module of the workspace under apps/ is read.
func TestWiringPackageRule_ChecksEveryApplicationModule(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	dirs := []string{
		filepath.Join(root, "libs", "core", "kernel"),
		filepath.Join(root, "apps", "desktop"),
		filepath.Join(root, "apps", "garden", "notes"),
		filepath.Join(root, "plugins", "todos"),
		filepath.Join(root, "tools", "checks", "structure", "go"),
	}
	got, err := listCheckedModules(root, dirs)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"libs/core/kernel", "apps/desktop", "apps/garden/notes"}; !slices.Equal(got, want) {
		t.Errorf("the rule reads %v, want %v", got, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
