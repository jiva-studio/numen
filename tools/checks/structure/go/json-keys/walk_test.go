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

// The walk from a boundary type follows pointers, arrays, maps and named lists. It skips unexported fields, fields without
// a key, types of other modules and the fields of a type that marshals itself, and an embedded type needs no key. A value
// that json.MarshalIndent writes is a boundary. A value that json.Marshal writes is none, nor are a call named
// MarshalIndent outside encoding/json, a generic function outside the boundary, a generic type, a call of a function
// field and a builtin.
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
	"encoding/json"
	"net/url"
	"slices"

	"fixture/other"
	"fixture/sdk"
)

type Memo struct{ Size int }

type Cover struct{ Color string }

type Chapter struct{ Pages int }

type Index struct{ Terms int }

type Book struct{ Isbn string }

type Shelf []Book

type Draft struct{ Words int }

type Note struct{ Body string }

type Sealed struct{ Hidden string }

func (Sealed) MarshalJSON() ([]byte, error) { return nil, nil }

type Caption struct{ Words string }

func (*Caption) MarshalText() ([]byte, error) { return nil, nil }

type Receipt struct{ Total int }

type Request struct {
	Title    string ` + quoteTag(`json:"title"`) + `
	cache    Memo
	Link     url.URL ` + quoteTag(`json:"link"`) + `
	Cover    *Cover ` + quoteTag(`json:"cover"`) + `
	Chapters [2]Chapter ` + quoteTag(`json:"chapters"`) + `
	Index    map[string]Index ` + quoteTag(`json:"index"`) + `
	Shelf    Shelf ` + quoteTag(`json:"shelf"`) + `
	Sealed   Sealed ` + quoteTag(`json:"sealed"`) + `
	Caption  Caption ` + quoteTag(`json:"caption"`) + `
	Skipped  Memo ` + quoteTag(`json:"-"`) + `
	Failure  error ` + quoteTag(`json:"failure"`) + `
	Inline   struct{ Depth int } ` + quoteTag(`json:"inline"`) + `
	Stamp
}

type Stamp struct {
	Year int ` + quoteTag(`json:"year"`) + `
}

type holder struct{ run func(int) int }

type Stack[T any] struct{ items []T }

func Register() {
	sdk.Handle(func(in Request) Request { return in })
	_ = slices.Index([]Draft{}, Draft{})
	_, _ = other.MarshalIndent(Note{}, "", "  ")
	_, _ = json.MarshalIndent(Receipt{}, "", "  ")
	_, _ = json.Marshal(Draft{})
	_ = len("")
	_ = Stack[Draft]{}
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
		"app.go:14 Color has no json tag",
		"app.go:16 Pages has no json tag",
		"app.go:18 Terms has no json tag",
		"app.go:20 Isbn has no json tag",
		"app.go:36 Total has no json tag",
		"app.go:50 Depth has no json tag",
	}
	if got := listDetails(violations); !slices.Equal(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

// A type that marshals itself still has its own keys and the keys of the tagged types its fields hold checked, in another
// package too; its fields may have no key.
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
	Edition int ` + quoteTag(`json:"Edition"`) + `
	Hidden  int
}

func (Envelope) MarshalJSON() ([]byte, error) { return nil, nil }
`,
	})
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	violations, _ := getJSONKeyViolations([]*packages.Package{findPackage(t, pkgs, "fixture/app")})
	want := []string{
		`app.go:8 Edition has non-camelCase json tag "Edition"`,
		`other.go:4 Name has non-camelCase json tag "Name"`,
		`other.go:9 Stars has non-camelCase json tag "Stars"`,
	}
	if got := listDetails(violations); !slices.Equal(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

// In a package that talks to an outside wire only the exported types are checked, also after an unexported one. In any
// other package the structs of variables and of functions are checked too, except an untagged one. A generated file is
// not read.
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

var answer struct {
	Code int ` + quoteTag(`json:"Code"`) + `
}

func read() {
	var page struct {
		Number int ` + quoteTag(`json:"Number"`) + `
	}
	_ = page
}
`,
		"tool/tool.go": `package tool

import "os/exec"

var _ = exec.ErrNotFound

type output struct {
	Lines int ` + quoteTag(`json:"Lines"`) + `
}
`,
		"app/a_generated.go": `// Code generated by a test. DO NOT EDIT.

package app

type Generated struct {
	Size int ` + quoteTag(`json:"Size"`) + `
}
`,
		"app/app.go": `package app

type Labels = map[string]string

type Card struct {
	Front string ` + quoteTag(`json:"front"`) + `
	draft struct {
		Back string ` + quoteTag(`json:"Back"`) + `
	}
}

var state struct {
	Phase int ` + quoteTag(`json:"Phase"`) + `
}

func Build() int {
	var report struct {
		Passed int ` + quoteTag(`json:"Passed"`) + `
	}
	_ = report
	local := struct{ Count int }{Count: 1}
	return local.Count
}
`,
	})
	violations, _ := getJSONKeyViolations(load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./..."))
	want := []string{
		`app.go:13 Phase has non-camelCase json tag "Phase"`,
		`app.go:18 Passed has non-camelCase json tag "Passed"`,
		`app.go:8 Back has non-camelCase json tag "Back"`,
		`remote.go:12 Items has non-camelCase json tag "Items"`,
	}
	if got := listDetails(violations); !slices.Equal(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

// A package without type information and a package of the protocol are skipped, the packages after them are read, and
// a violation that a package and its test variant both hold is reported once. The tags of every package are counted.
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
	if _, checked := getJSONKeyViolations([]*packages.Package{app, app}); checked != 2 {
		t.Errorf("%d tags are checked in two packages of one tag, want 2", checked)
	}
	violations, _ := getJSONKeyViolations(append([]*packages.Package{&untyped}, pkgs...))
	want := []string{`app.go:4 Front has non-camelCase json tag "Front"`}
	if got := listDetails(violations); !slices.Equal(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}
