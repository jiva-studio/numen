// Package drivennousecase is the check `go/driven-no-usecase`, run on the tree with the planted violations that prove it.
package drivennousecase

import (
	"os"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

// A driven adapter owns one technology. It runs no use case, neither by calling one nor through a function
// the container fills with a use case call, nor by holding a value of a use case type. The role is the one `go/adapter-role` reads.
func TestNoDrivenAdapterRunsAUseCase(t *testing.T) {
	if testing.Short() {
		t.Skip("loads and type-checks libs/core/kernel, apps/desktop and apps/cli")
	}
	adapters, core := load.LoadAdapterUniverse(t)
	driven := 0
	for _, role := range load.ListAdapterRoles(adapters, core, load.CoreImportPath) {
		if role.IsDriven() {
			driven++
		}
	}
	if driven < 5 {
		t.Fatalf("%d driven adapters read: the rule is checked against nothing", driven)
	}
	for _, one := range listViolations(adapters, core, load.CoreImportPath) {
		t.Errorf("%s: %s runs a use case in a driven adapter", one.Position, one.Name)
	}
}

// The shape of ConnectionRowsSource.Refresh is found: a function field of a driven adapter that the
// container fills with a use case method, with a closure that calls one, or that a call passes a use case
// method for, or a value of a use case type that a field or a parameter of a driven adapter takes; a call
// of a use case and a use case function in a driven package is found, a use case type named in its
// interface passes, and a driving adapter and a function the container writes itself pass.
func TestDrivenRule_FindsTheUseCaseRunByADrivenAdapter(t *testing.T) {
	pkgs := load.LoadFixture(t, load.WriteTreeFixture(t, getFixture()))
	var adapters []*packages.Package
	for _, pkg := range pkgs {
		if load.IsInLayer(pkg.PkgPath, "fixture", "adapter") {
			adapters = append(adapters, pkg)
		}
	}
	got := load.FormatFindings(listViolations(adapters, pkgs, "fixture"))
	want := []string{
		"typed.go:13 fixture/usecase/configure.Execute",
		"typed.go:15 fixture/usecase/configure.Count",
		"wire.go:15 rows.Refresh",
		"wire.go:16 rows.Refresh",
		"wire.go:18 rows.Refresh",
		"wire.go:19 Each",
		"wire.go:23 held.Notify",
		"wire.go:24 New",
		"wire.go:27 Each",
		"wire.go:30 Each",
		"wire.go:31 Each",
		"wire.go:32 Each",
		"wire.go:34 Each",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}

func getFixture() map[string]string {
	return map[string]string{
		"port/connectionport/ports.go": `package connectionport

type Repository interface{ ListUses(id string) ([]string, error) }
`,
		"usecase/configure/configure.go": `package configure

import "context"

type Configure struct{}

func (*Configure) Execute(ctx context.Context, ids ...string) error { return nil }

func (*Configure) Reload(id string) error { return nil }

func Count() int { return 0 }
`,
		"adapter/rows/rows.go": `package rows

import "context"

type Source struct {
	Refresh func(ctx context.Context, ids ...string) error
}

type Rows struct{ source Source }

func New(source Source) *Rows { return &Rows{source: source} }

func (r *Rows) ListUses(id string) ([]string, error) {
	return nil, r.source.Refresh(context.Background(), id)
}

func Each(run func(id string) error) error { return run("") }
`,
		"adapter/typed/typed.go": `package typed

import (
	"context"

	"fixture/usecase/configure"
)

type Typed struct{ Use *configure.Configure }

func (Typed) ListUses(id string) ([]string, error) { return nil, nil }

func (t Typed) Reset() error { return t.Use.Execute(context.Background()) }

func Size() int { return configure.Count() }
`,
		"adapter/held/held.go": `package held

type Options struct{ Notify interface{ Reload(id string) error } }

type Held struct{ options Options }

func New(options Options, extra interface{ Reload(id string) error }) *Held {
	return &Held{options: options}
}

func (*Held) ListUses(id string) ([]string, error) { return nil, nil }
`,
		"adapter/clean/clean.go": `package clean

type Source struct{ Refresh func() error }

type Clean struct{ source Source }

func New(source Source) Clean { return Clean{source: source} }

func (Clean) ListUses(id string) ([]string, error) { return nil, nil }
`,
		"adapter/cli/cli.go": `package cli

import (
	"context"

	"fixture/usecase/configure"
)

func Run(use *configure.Configure, each func(id string) error) error {
	_ = use.Execute(context.Background())
	return each("")
}
`,
		"adapter/hook/hook.go": `package hook

import "fixture/usecase/configure"

type Hook struct{ use *configure.Configure }

func New(use *configure.Configure) Hook { return Hook{use: use} }

func (h Hook) Reload(id string) error { return h.use.Reload(id) }
`,
		"container/wire.go": `package container

import (
	"context"

	"fixture/adapter/clean"
	"fixture/adapter/cli"
	"fixture/adapter/held"
	"fixture/adapter/hook"
	"fixture/adapter/rows"
	"fixture/usecase/configure"
)

func Wire(use *configure.Configure) {
	rows.New(rows.Source{Refresh: use.Execute})
	rows.New(rows.Source{Refresh: func(ctx context.Context, ids ...string) error { return use.Execute(ctx, ids...) }})
	var source rows.Source
	source.Refresh = use.Execute
	_ = rows.Each(use.Reload)
	_ = rows.Each(func(string) error { return nil })
	clean.New(clean.Source{Refresh: func() error { return nil }})
	_ = cli.Run(use, use.Reload)
	held.New(held.Options{Notify: use}, nil)
	held.New(held.Options{}, use)
	held.New(held.Options{Notify: plain{}}, plain{})
	local := use.Reload
	_ = rows.Each(local)
	var assigned func(string) error
	assigned = func(id string) error { return use.Reload(id) }
	_ = rows.Each(assigned)
	_ = rows.Each(getReloader(use))
	_ = rows.Each(hook.New(use).Reload)
	wrapped := hook.New(use)
	_ = rows.Each(wrapped.Reload)
	plainFn := func(string) error { return nil }
	_ = rows.Each(plainFn)
	_ = rows.Each(getPlain())
	_ = cli.Run(use, local)
	_ = cli.Run(use, hook.New(use).Reload)
}

func getReloader(use *configure.Configure) func(string) error { return use.Reload }

func getPlain() func(string) error { return func(string) error { return nil } }

type plain struct{}

func (plain) Reload(string) error { return nil }
`,
	}
}
