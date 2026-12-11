package jsonkeys

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func quoteTag(text string) string { return "`" + text + "`" }

func listDetails(violations []jsonKeyViolation) []string {
	var details []string
	for _, one := range violations {
		details = append(details, filepath.Base(one.position)+" "+one.detail)
	}
	slices.Sort(details)
	return details
}

func findPackage(t *testing.T, pkgs []*packages.Package, pkgPath string) *packages.Package {
	t.Helper()
	for _, pkg := range pkgs {
		if pkg.PkgPath == pkgPath && !load.IsTestVariant(pkg) {
			return pkg
		}
	}
	t.Fatalf("package %s is not loaded", pkgPath)
	return nil
}

// The walk from a boundary type follows pointers, arrays, maps and named lists, and leaves unexported fields, types of
// other modules and the fields of a type that marshals itself alone. A call named MarshalIndent outside encoding/json,
// a generic function outside the boundary and a call of a function field are no boundary.
func TestJSONKeysRule_ChecksEveryTypeInsideABoundaryType(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"sdk/sdk.go": `package sdk

func Handle[Req, Res any](fn func(Req) Res) {}
`,
		"other/other.go": `package other

func MarshalIndent(v any, prefix, indent string) ([]byte, error) { return nil, nil }
`,
		"app/app.go": `package app

import (
	"net/url"
	"slices"

	"fixture/other"
	"fixture/sdk"
)

type Memo struct{ Size int }

type Cover struct{ Colour string }

type Chapter struct{ Pages int }

type Index struct{ Terms int }

type Book struct{ Isbn string }

type Shelf []Book

type Draft struct{ Words int }

type Note struct{ Body string }

type Sealed struct{ Hidden string }

func (Sealed) MarshalJSON() ([]byte, error) { return nil, nil }

type Request struct {
	Title    string ` + quoteTag(`json:"title"`) + `
	cache    Memo
	Link     url.URL ` + quoteTag(`json:"link"`) + `
	Cover    *Cover ` + quoteTag(`json:"cover"`) + `
	Chapters [2]Chapter ` + quoteTag(`json:"chapters"`) + `
	Index    map[string]Index ` + quoteTag(`json:"index"`) + `
	Shelf    Shelf ` + quoteTag(`json:"shelf"`) + `
	Sealed   Sealed ` + quoteTag(`json:"sealed"`) + `
}

type holder struct{ run func(int) int }

func Register() {
	sdk.Handle(func(in Request) Request { return in })
	_ = slices.Index([]Draft{}, Draft{})
	_, _ = other.MarshalIndent(Note{}, "", "  ")
	var h holder
	_ = h.run
	var err error
	_ = err.Error()
	_ = h.run(1)
}
`,
	})
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	violations, _ := getJSONKeyViolations([]*packages.Package{findPackage(t, pkgs, "fixture/app")})
	want := []string{
		"app.go:13 Colour has no json tag",
		"app.go:15 Pages has no json tag",
		"app.go:17 Terms has no json tag",
		"app.go:19 Isbn has no json tag",
	}
	if got := listDetails(violations); !slices.Equal(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

// A type that marshals itself still has the keys of the tagged types its fields hold checked, in another package too.
func TestJSONKeysRule_ChecksTheTaggedTypesOfATypeThatMarshalsItself(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"other/other.go": `package other

type Author struct {
	Name string ` + quoteTag(`json:"Name"`) + `
	Born int
}

type Reviews []struct {
	Stars int ` + quoteTag(`json:"Stars"`) + `
}
`,
		"app/app.go": `package app

import "fixture/other"

type Envelope struct {
	Author  other.Author ` + quoteTag(`json:"author"`) + `
	Reviews other.Reviews ` + quoteTag(`json:"reviews"`) + `
}

func (Envelope) MarshalJSON() ([]byte, error) { return nil, nil }
`,
	})
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	violations, _ := getJSONKeyViolations([]*packages.Package{findPackage(t, pkgs, "fixture/app")})
	want := []string{
		`other.go:4 Name has non-camelCase json tag "Name"`,
		`other.go:9 Stars has non-camelCase json tag "Stars"`,
	}
	if got := listDetails(violations); !slices.Equal(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

// An exported type after an unexported one of a package that talks to an outside wire is checked; an alias of an
// unnamed type, an untagged struct of a function and an unexported struct field with its own struct are read without
// a finding for the untagged struct.
func TestJSONKeysRule_ReadsEveryDeclarationOfAGroup(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"remote/remote.go": `package remote

import "net/http"

var _ = http.MethodGet

type (
	page struct {
		Size int ` + quoteTag(`json:"Size"`) + `
	}
	Feed struct {
		Items int ` + quoteTag(`json:"Items"`) + `
	}
)
`,
		"app/app.go": `package app

type Labels = map[string]string

type Card struct {
	Front string ` + quoteTag(`json:"front"`) + `
	draft struct {
		Back string ` + quoteTag(`json:"Back"`) + `
	}
}

func Build() int {
	local := struct{ Count int }{Count: 1}
	return local.Count
}
`,
	})
	violations, _ := getJSONKeyViolations(load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./..."))
	want := []string{
		`app.go:8 Back has non-camelCase json tag "Back"`,
		`remote.go:12 Items has non-camelCase json tag "Items"`,
	}
	if got := listDetails(violations); !slices.Equal(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

// A package without type information and a package of the protocol are skipped, the packages after them are read, and
// a violation that a package and its test variant both hold is reported once.
func TestGetJSONKeyViolations_ReportsEachViolationOnceAndSkipsPackagesItCannotRead(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"app/app.go": `package app

type Card struct {
	Front string ` + quoteTag(`json:"Front"`) + `
}
`,
		"app/app_test.go": `package app

func shuffle() {}
`,
	})
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	app := findPackage(t, pkgs, "fixture/app")
	untyped, protocol := *app, *app
	untyped.TypesInfo = nil
	protocol.PkgPath = load.Wire + "/gen"
	if got, _ := getJSONKeyViolations([]*packages.Package{&protocol}); len(got) != 0 {
		t.Errorf("violations = %v in a package of the protocol, want none", got)
	}
	violations, _ := getJSONKeyViolations(append([]*packages.Package{&untyped}, pkgs...))
	want := []string{`app.go:4 Front has non-camelCase json tag "Front"`}
	if got := listDetails(violations); !slices.Equal(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}
