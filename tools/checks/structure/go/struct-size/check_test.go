package structsize

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// The rule counts the methods a type takes from embedded interfaces and from embedded structs, counts a
// function-typed field as a field, and reads no interface and no type outside its layers.
func TestStructSizeRule_CountsPromotedMethodsAndFunctionFields(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"adapter/store/store.go": `package store

type Reader interface{ Read() string }

type Writer interface{ Write(string) }

type Both struct {
	Reader
	Writer
}

type Outer struct{ Both }

type Callbacks struct {
	A, B, C func()
}

type Small struct{ name string }

func (Small) One() {}

type Wide interface {
	Reader
	Writer
}
`,
		"domain/domain.go": `package domain

type Free struct{ A, B, C, D int }
`,
	})
	getLimit := func(path string) (structLimit, bool) {
		return structLimit{methods: 1, fields: 2}, strings.HasPrefix(path, "fixture/adapter")
	}
	found, read := getOversizedTypes(load.LoadFixture(t, dir), getLimit)
	want := []string{
		"store.go:12 store.Outer has 2 methods, more than 1",
		"store.go:14 store.Callbacks has 3 fields, more than 2",
		"store.go:7 store.Both has 2 methods, more than 1",
	}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
	if read != 4 {
		t.Errorf("%d types read, want 4", read)
	}
}

func TestStructSizeRule_CountsFieldsOfEmbeddedStructs(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"adapter/store/store.go": `package store

type Places struct{ a, b int }

type Stores struct {
	Places
	c int
}

type Wiring struct {
	Stores
	d int
}

type Plain struct{ a, b int }
`,
	})
	getLimit := func(path string) (structLimit, bool) {
		return structLimit{methods: 100, fields: 3}, strings.HasPrefix(path, "fixture/adapter")
	}
	found, _ := getOversizedTypes(load.LoadFixture(t, dir), getLimit)
	want := []string{"store.go:10 store.Wiring has 4 fields, more than 3"}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}

// A type that groups its ports into sub-structs of its package counts their leaf fields, however deep the
// grouping goes; a struct of another package that a field holds stays one field.
func TestStructSizeRule_CountsLeafFieldsOfNamedStructFields(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"domain/domain.go": `package domain

type Note struct{ ID, Title, Body, Path string }
`,
		"usecase/session/session.go": `package session

import "fixture/domain"

type WindowPorts struct{ a, b, c int }

type VaultPorts struct {
	d    int
	Deep DeepPorts
}

type DeepPorts struct{ e, f int }

type Deps struct {
	Window WindowPorts
	Vault  *VaultPorts
	Note   domain.Note
	out    int
}

type Tree struct {
	Next *Tree
	a    int
}

type Flat struct{ a, b, c int }
`,
	})
	getLimit := func(path string) (structLimit, bool) {
		return structLimit{methods: 100, fields: 5}, strings.HasPrefix(path, "fixture/usecase")
	}
	found, _ := getOversizedTypes(load.LoadFixture(t, dir), getLimit)
	want := []string{"session.go:14 session.Deps has 8 fields, more than 5"}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}

// Container and adapter types count the leaf fields of their groups.
func TestStructSizeRule_CountsLeafFieldsAcrossLayers(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"container/wiring.go": `package container

type A struct{ a1, a2, a3, a4, a5 int }
type B struct{ b1, b2, b3, b4, b5 int }
type C struct{ c1, c2, c3, c4, c5 int }

type Holder struct {
	A A
	B B
	C C
}

type EmbeddingHolder struct {
	A
	B
	C
}

type Builder struct {
	A A
	B B
	C C
}

func (Builder) Build() {}

type Wide struct{ a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13 int }

type WideBuilder struct{ a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13 int }

func (WideBuilder) Build() {}
`,
		"adapter/hidden/hidden.go": `package hidden

type G1 struct{ a1, a2, a3, a4, a5, a6, a7, a8, a9, a10 int }
type G2 struct{ b1, b2, b3, b4, b5, b6, b7, b8, b9, b10 int }
type G3 struct{ c1, c2, c3, c4, c5, c6, c7, c8, c9, c10 int }

type Hider struct {
	G1 G1
	G2 G2
	G3 G3
}

func (Hider) Serve() {}
`,
	})
	getLimit := func(path string) (structLimit, bool) {
		limit, ok := getStructLimit(strings.TrimPrefix(path, "fixture/"))
		limit.fields = 12
		return limit, ok
	}
	found, _ := getOversizedTypes(load.LoadFixture(t, dir), getLimit)
	want := []string{
		"hidden.go:7 hidden.Hider has 30 fields, more than 12",
		"wiring.go:13 container.EmbeddingHolder has 15 fields, more than 12",
		"wiring.go:19 container.Builder has 15 fields, more than 12",
		"wiring.go:27 container.Wide has 13 fields, more than 12",
		"wiring.go:29 container.WideBuilder has 13 fields, more than 12",
		"wiring.go:7 container.Holder has 15 fields, more than 12",
	}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}

// A plugin's use cases, driving and driven adapters and composition root take the limits of the same layers of
// the kernel, its domain and its test support take none, and every package of a library takes the adapter's
// for a type with behavior.
func TestStructSizeRule_LimitsPluginLayersAndLibrariesLikeTheKernel(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"backend/usecase/pull/pull.go":            "package pull\n\ntype Deps " + getStructOfFields(13) + "\n",
		"backend/usecase/pulltest/pulltest.go":    "package pulltest\n\ntype World " + getStructOfFields(40) + "\n",
		"backend/service/sync/sync.go":            "package sync\n\ntype Service " + getStructOfFields(16) + "\n",
		"backend/internal/adapter/cloud/cloud.go": "package cloud\n\ntype Client " + getStructOfFields(16) + "\n",
		"backend/wire/wire.go":                    "package wire\n\ntype Parts " + getStructOfFields(16) + "\n",
		"backend/assembly/assembly.go":            "package assembly\n\ntype Uses " + getStructOfFields(16) + "\n",
		"backend/domain/domain.go":                "package domain\n\ntype Vault " + getStructOfFields(40) + "\n",
	})
	found, _ := getOversizedTypes(load.LoadFixture(t, dir), func(path string) (structLimit, bool) {
		return getPluginStructLimit(strings.TrimPrefix(path, "fixture/"))
	})
	want := []string{
		"assembly.go:3 assembly.Uses has 16 fields, more than 15",
		"cloud.go:3 cloud.Client has 16 fields, more than 15",
		"pull.go:3 pull.Deps has 13 fields, more than 12",
		"sync.go:3 sync.Service has 16 fields, more than 15",
		"wire.go:3 wire.Parts has 16 fields, more than 15",
	}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}

	library := load.WriteTreeFixture(t, map[string]string{
		"manifest/manifest.go":       "package manifest\n\ntype Manifest " + getStructOfFields(16) + "\n\nfunc (Manifest) Check() {}\n",
		"catalogtest/catalogtest.go": "package catalogtest\n\ntype World " + getStructOfFields(40) + "\n",
	})
	found, _ = getOversizedTypes(load.LoadFixture(t, library), func(path string) (structLimit, bool) {
		return getLibraryStructLimit(strings.TrimPrefix(path, "fixture/"))
	})
	want = []string{"manifest.go:3 manifest.Manifest has 16 fields, more than 15"}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}

	app := load.WriteTreeFixture(t, map[string]string{
		"app/app.go":         "package app\n\ntype Options " + getStructOfFields(16) + "\n",
		"apptest/apptest.go": "package apptest\n\ntype World " + getStructOfFields(40) + "\n",
	})
	found, _ = getOversizedTypes(load.LoadFixture(t, app), func(path string) (structLimit, bool) {
		return getAppStructLimit(strings.TrimPrefix(path, "fixture/"))
	})
	want = []string{"app.go:3 app.Options has 16 fields, more than 15"}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}

// A library type without methods and without package functions that take it first is data and has no field
// limit. A method, own or promoted from an embedded field, makes it an object with the adapter's limits, and a
// package function counts as a method when the type or a pointer to it is its first parameter. The kernel and
// the plugins count no package functions.
func TestStructSizeRule_SeparatesLibraryDataFromObjects(t *testing.T) {
	library := load.WriteTreeFixture(t, map[string]string{
		"format/data.go":   "package format\n\ntype Data " + getStructOfFields(30) + "\n",
		"format/parsed.go": "package format\n\ntype Parsed " + getStructOfFields(30) + "\n\nfunc (Parsed) Check() {}\n",
		"format/envy.go": "package format\n\ntype Envy struct{ name string }\n\n" +
			getFunctionList("readEnvy", "e *Envy, n int") + "\n",
		"format/second.go": "package format\n\ntype Second " + getStructOfFields(30) + "\n\n" +
			getFunctionList("readSecond", "n int, s *Second") + "\n",
		"format/holder.go": "package format\n\ntype Holder struct {\n\tBase\n\t" +
			strings.TrimSuffix(strings.TrimPrefix(getStructOfFields(29), "struct{ "), " }") + "\n}\n\ntype Base struct{}\n\nfunc (Base) Close() {}\n",
	})
	found, _ := getOversizedTypes(load.LoadFixture(t, library), func(path string) (structLimit, bool) {
		return getLibraryStructLimit(strings.TrimPrefix(path, "fixture/"))
	})
	want := []string{
		"envy.go:3 format.Envy has 25 methods (25 of them package functions), more than 20",
		"holder.go:3 format.Holder has 29 fields, more than 15",
		"parsed.go:3 format.Parsed has 30 fields, more than 15",
	}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}

	plugin := load.WriteTreeFixture(t, map[string]string{
		"backend/service/sync/sync.go": "package sync\n\ntype Service struct{ name string }\n\n" +
			getFunctionList("readService", "s *Service") + "\n",
	})
	found, _ = getOversizedTypes(load.LoadFixture(t, plugin), func(path string) (structLimit, bool) {
		return getPluginStructLimit(strings.TrimPrefix(path, "fixture/"))
	})
	if got := load.FormatFindings(found); len(got) != 0 {
		t.Errorf("the rule rejects %v in a plugin, want nothing", got)
	}
}

func getStructOfFields(n int) string {
	var names []string
	for i := range n {
		names = append(names, "f"+strconv.Itoa(i))
	}
	return "struct{ " + strings.Join(names, ", ") + " int }"
}

func getFunctionList(prefix, params string) string {
	var lines []string
	for i := range 25 {
		lines = append(lines, "func "+prefix+strconv.Itoa(i)+"("+params+") {}")
	}
	return strings.Join(lines, "\n")
}
