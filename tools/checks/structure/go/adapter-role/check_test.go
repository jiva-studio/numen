// Package adapterrole is the check `go/adapter-role`, run on the tree with the planted violations that prove it.
package adapterrole

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

// An adapter is driving when it calls a use case and driven when it implements a port. A driving adapter
// reaches the core only through use cases, and a driven adapter imports no use case package and no composition
// root. The rules read the role from the type-checked code.
func TestEveryAdapterHasOneRoleAndADrivingOneReachesNoPort(t *testing.T) {
	if testing.Short() {
		t.Skip("loads and type-checks libs/core/kernel and the applications")
	}
	adapters, core := load.LoadAdapterUniverse(t)
	roles := load.ListAdapterRoles(adapters, core, load.CoreImportPath)
	t.Run("AnAdapterIsDrivingOrDrivenNotBoth", func(t *testing.T) {
		checkAdapterHasOneRole(t, roles)
	})
	t.Run("ADrivingAdapterReferencesNoPort", func(t *testing.T) {
		checkDrivingAdapterReferencesNoPort(t, adapters, core, roles)
	})
	t.Run("ADrivenAdapterImportsNoUseCase", func(t *testing.T) {
		checkDrivenAdapterImportsNoUseCase(t, adapters, roles)
	})
}

// A package is classified by what it references and what it implements, a pointer receiver included;
// a package with both roles is reported, an alias declared under usecase/ counts as the port type it
// stands for, and a driving package's reference to a port is found through such an alias.
func TestAdapterRoleRule_ClassifiesByStructure(t *testing.T) {
	pkgs := load.LoadFixture(t, load.WriteTreeFixture(t, getAdapterRoleFixture()))
	var adapters []*packages.Package
	for _, pkg := range pkgs {
		if load.IsInLayer(pkg.PkgPath, "fixture", "adapter") {
			adapters = append(adapters, pkg)
		}
	}
	roles := load.ListAdapterRoles(adapters, pkgs, "fixture")
	var got []string
	for _, role := range roles {
		got = append(got, role.PkgPath+" "+strings.Join(describeRole(role), "+"))
	}
	want := []string{
		"fixture/adapter/aliased ",
		"fixture/adapter/cache driven",
		"fixture/adapter/cli driving",
		"fixture/adapter/execs ",
		"fixture/adapter/mixed driving+driven",
		"fixture/adapter/store driven",
		"fixture/adapter/warm driving",
		"fixture/adapter/window driving",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the roles are %v, want %v", got, want)
	}
	refs := load.FormatFindings(getPortReferences(adapters, pkgs, roles, "fixture"))
	if want := []string{"warm.go:5 fixture/usecase/find.Cache", "window.go:8 fixture/port/noteport.Note", "window.go:8 fixture/port/noteport.Title"}; !slices.Equal(refs, want) {
		t.Errorf("the port references are %v, want %v", refs, want)
	}
}

// A port is an interface with methods under port/, or a named interface of a use case package that a use case holds as
// a field or takes as a parameter of an exported function; the contract of a use case that no other use case holds is not
// one, and the ports found through the use cases only add to the ones under port/.
func TestPortInterfaces_ReadsThePortsByTheirRole(t *testing.T) {
	pkgs := load.LoadFixture(t, load.WriteTreeFixture(t, getAdapterRoleFixture()))
	var got []string
	for _, port := range load.ListPortInterfaces(pkgs, "fixture") {
		got = append(got, port.Name)
	}
	slices.Sort(got)
	want := []string{"fixture/port/noteport.Notes", "fixture/usecase/find.Cache"}
	if !slices.Equal(got, want) {
		t.Errorf("the ports are %v, want %v", got, want)
	}
	for _, old := range load.ListDeclaredPortInterfaces(pkgs, "fixture") {
		if !slices.ContainsFunc(load.ListPortInterfaces(pkgs, "fixture"), func(one load.PortInterface) bool { return one.Name == old.Name }) {
			t.Errorf("%s is a port under port/ and is missing from the ports", old.Name)
		}
	}
}

// No marker interface, constraint, alias, interface of the domain, test or test support is a port, and neither is an
// interface that a use case takes only in an unexported function or in a method.
func TestPortInterfaces_ExcludesPortsWithoutAUseCase(t *testing.T) {
	pkgs := load.LoadFixture(t, load.WriteTreeFixture(t, map[string]string{
		"port/store/store.go": `package store

type Repo interface{ Save(id string) error }

type Marker interface{}

type Number interface{ ~int | ~string }

type Constraint interface {
	~int
	Save(id string) error
}

type Alias = Repo

type Memory struct{}

func (Memory) Save(string) error { return nil }
`,
		"domain/model/model.go": "package model\n\ntype Reader interface{ Read() error }\n\ntype Holder struct{ reader Reader }\n",
		"usecase/save/save.go": `package save

import (
	"fixture/domain/model"
	"fixture/port/store"
)

type Pointed interface{ Point() }

type Listed interface{ List() }

type Mapped interface{ Map() }

type Queued interface{ Queue() }

type Unused interface{ Ping() }

type Unexported interface{ Hide() }

type InMethod interface{ Run() }

type Empty interface{}

type Constraint interface {
	~string
	Run()
}

type Count int

type Service struct {
	repo   store.Repo
	point  *Pointed
	list   []Listed
	byName map[string][2]Mapped
	queue  chan Queued
	reader model.Reader
	empty  Empty
	err    error
	plain  int
}

const version = 1

func New(r store.Repo) *Service { return &Service{repo: r} }

func help(u Unexported) {}

func (s *Service) Method(u InMethod) {}

func Convert[T Constraint](value T) {}
`,
		"usecase/save/save_test.go":    "package save\n\ntype Checked interface{ Check() }\n\ntype holder struct{ checked Checked }\n",
		"usecase/savetest/savetest.go": "package savetest\n\ntype Support interface{ Support() }\n\ntype Holder struct{ support Support }\n",
	}))
	var got []string
	for _, port := range load.ListPortInterfaces(pkgs, "fixture") {
		got = append(got, port.Name)
	}
	slices.Sort(got)
	want := []string{
		"fixture/port/store.Repo",
		"fixture/usecase/save.Listed",
		"fixture/usecase/save.Mapped",
		"fixture/usecase/save.Pointed",
		"fixture/usecase/save.Queued",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the ports are %v, want %v", got, want)
	}
}

// Only a type that the adapter declares and that can be built implements a port: no alias, no interface and no generic
// type. A reference to a port of a use case package makes an adapter not driving.
func TestAdapterRoleRule_ExcludesAliasesInterfacesAndGenericTypes(t *testing.T) {
	pkgs := load.LoadFixture(t, load.WriteTreeFixture(t, map[string]string{
		"port/store/store.go": `package store

type Repo interface{ Save(id string) error }

type Memory struct{}

func (Memory) Save(string) error { return nil }
`,
		"usecase/save/save.go": `package save

type Notifier interface{ Notify() }

type Service struct{ notifier Notifier }
`,
		"adapter/named/named.go": `package named

import "fixture/port/store"

const Marker = 1

type Alias = store.Memory

type Number = int

type Saver interface{ Save(string) error }

type Generic[T any] struct{}

func (Generic[T]) Save(string) error { return nil }

func Use(n Number, err error) string { return err.Error() }
`,
		"adapter/notified/notified.go": "package notified\n\nimport \"fixture/usecase/save\"\n\nvar _ save.Notifier\n",
	}))
	adapters := slices.DeleteFunc(slices.Clone(pkgs), func(pkg *packages.Package) bool {
		return !load.IsInLayer(pkg.PkgPath, "fixture", "adapter")
	})
	slices.Reverse(adapters)
	roles := load.ListAdapterRoles(adapters, pkgs, "fixture")
	want := []load.AdapterRole{{PkgPath: "fixture/adapter/named"}, {PkgPath: "fixture/adapter/notified"}}
	if !slices.Equal(roles, want) {
		t.Errorf("the roles are %+v, want %+v", roles, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}

// A driven adapter imports no use case package, also for a port declared there, and not the composition root.
func TestDrivenImportRule_FindsAUseCaseImportOfADrivenAdapter(t *testing.T) {
	files := getAdapterRoleFixture()
	files["container/container.go"] = "package container\n"
	files["adapter/keyed/keyed.go"] = `package keyed

import (
	"fixture/usecase/find"
	_ "fixture/container"
)

type Keyed struct{ cache find.Cache }

func (Keyed) Read() string { return "" }
`
	pkgs := load.LoadFixture(t, load.WriteTreeFixture(t, files))
	var adapters []*packages.Package
	for _, pkg := range pkgs {
		if load.IsInLayer(pkg.PkgPath, "fixture", "adapter") {
			adapters = append(adapters, pkg)
		}
	}
	roles := load.ListAdapterRoles(adapters, pkgs, "fixture")
	got := load.FormatFindings(getDrivenImports(adapters, roles, "fixture"))
	if want := []string{"keyed.go:4 fixture/usecase/find", "keyed.go:5 fixture/container"}; !slices.Equal(got, want) {
		t.Errorf("the rule refuses %v, want %v", got, want)
	}
}
