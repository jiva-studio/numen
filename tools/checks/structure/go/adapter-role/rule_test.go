package adapterrole

import (
	"go/types"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func getPortReferences(adapters, core []*packages.Package, roles []load.AdapterRole, root string) []load.Finding {
	driving := map[string]bool{}
	for _, role := range roles {
		driving[role.PkgPath] = role.IsDriving()
	}
	ports := load.ListPortInterfaces(core, root)
	isPort := func(object types.Object) bool {
		return load.IsInLayer(object.Pkg().Path(), root, "port") || load.IsPortType(object, ports)
	}
	var found []load.Finding
	for _, pkg := range adapters {
		if driving[pkg.PkgPath] {
			found = append(found, load.ListReferences(pkg, isPort, load.GetDeclaredObject)...)
		}
	}
	return load.SortFindings(found)
}

func checkAdapterHasOneRole(t *testing.T, roles []load.AdapterRole) {
	t.Helper()
	driving, driven := 0, 0
	for _, role := range roles {
		if role.IsDriving() {
			driving++
		}
		if role.IsDriven() {
			driven++
		}
		if role.IsDriving() && role.IsDriven() {
			t.Errorf("%s is driving and driven: %s references %s, and %s %s",
				role.PkgPath, role.DrivingBy.Position, role.DrivingBy.Name, role.DrivenBy.Position, role.DrivenBy.Name)
		}
	}

	// A classification that finds no adapter of either kind is checked against nothing.
	if len(roles) == 0 || driving == 0 || driven == 0 {
		t.Fatalf("%d adapters read, %d driving and %d driven: the rule is checked against nothing", len(roles), driving, driven)
	}
}

func checkDrivingAdapterReferencesNoPort(t *testing.T, adapters, core []*packages.Package, roles []load.AdapterRole) {
	t.Helper()
	for _, one := range getPortReferences(adapters, core, roles, load.CoreImportPath) {
		t.Errorf("%s references %s: a driving adapter reaches the core through a use case", one.Position, one.Name)
	}
	driving := 0
	for _, role := range roles {
		if role.IsDriving() {
			driving++
		}
	}
	if driving < 5 {
		t.Fatalf("%d driving adapters read: the rule is checked against nothing", driving)
	}
}

func getAdapterRoleFixture() map[string]string {
	return map[string]string{
		"port/noteport/noteport.go": `package noteport

type Notes interface{ Read() string }

type Note struct{ Title string }
`,
		"usecase/find/find.go": `package find

import "fixture/port/noteport"

type Find struct{ notes noteport.Notes }

func New(notes noteport.Notes) *Find { return &Find{notes: notes} }

func (f *Find) Execute() string { return f.notes.Read() }
`,
		"usecase/find/ports.go": `package find

type Cache interface{ Get() string }

type Executor interface{ Execute() string }

func NewCached(c Cache) *Find { return &Find{} }
`,
		"usecase/find/findtest/support.go": `package fixturedata

import "fixture/usecase/find"

type Harness struct { Caller find.Executor }
`,
		"adapter/cache/cache.go": `package cache

type Cache struct{}

func (Cache) Get() string { return "" }
`,
		"adapter/execs/execs.go": `package execs

type Exec struct{}

func (Exec) Execute() string { return "" }
`,
		"adapter/warm/warm.go": `package warm

import "fixture/usecase/find"

func Warm(f *find.Find, c find.Cache) {}
`,
		"usecase/find/findcontract/findcontract.go": `package findcontract

import "fixture/port/noteport"

type Note = noteport.Note
`,
		"adapter/cli/cli.go": `package cli

import "fixture/usecase/find"

func Run(f *find.Find) string { return f.Execute() }
`,
		"adapter/window/window.go": `package window

import (
	"fixture/usecase/find"
	"fixture/usecase/find/findcontract"
)

func Show(f *find.Find) findcontract.Note { return findcontract.Note{Title: f.Execute()} }
`,
		"adapter/store/store.go": `package store

type Store struct{}

func (*Store) Read() string { return "" }
`,
		"adapter/mixed/mixed.go": `package mixed

import "fixture/usecase/find"

type Memory struct{}

func (Memory) Read() string { return "" }

func Open() *find.Find { return find.New(Memory{}) }
`,
		"adapter/aliased/aliased.go": `package aliased

import "fixture/usecase/find/findcontract"

func Title(n findcontract.Note) string { return n.Title }
`,
	}
}

func describeRole(role load.AdapterRole) []string {
	var kinds []string
	if role.IsDriving() {
		kinds = append(kinds, "driving")
	}
	if role.IsDriven() {
		kinds = append(kinds, "driven")
	}
	return kinds
}

// getDrivenImports lists the imports of a use case package or of the composition root in the non-test files of the
// adapters that are driven and not driving; one with both roles is reported by checkAdapterHasOneRole.
func getDrivenImports(adapters []*packages.Package, roles []load.AdapterRole, root string) []load.Finding {
	driven := map[string]bool{}
	for _, role := range roles {
		driven[role.PkgPath] = role.IsDriven() && !role.IsDriving()
	}
	var found []load.Finding
	for _, pkg := range adapters {
		if !driven[pkg.PkgPath] {
			continue
		}
		for _, file := range pkg.Syntax {
			if strings.HasSuffix(pkg.Fset.Position(file.Pos()).Filename, "_test.go") {
				continue
			}
			for _, imp := range file.Imports {
				to, err := strconv.Unquote(imp.Path.Value)
				if err == nil && (load.IsInLayer(to, root, "usecase") || load.IsInLayer(to, root, "container")) {
					found = append(found, load.NewFinding(pkg.Fset, imp.Pos(), to))
				}
			}
		}
	}
	return load.SortFindings(found)
}

func checkDrivenAdapterImportsNoUseCase(t *testing.T, adapters []*packages.Package, roles []load.AdapterRole) {
	t.Helper()
	for _, one := range getDrivenImports(adapters, roles, load.CoreImportPath) {
		t.Errorf("%s imports %s: a driven adapter implements a port and imports no use case and no composition root", one.Position, one.Name)
	}
}
