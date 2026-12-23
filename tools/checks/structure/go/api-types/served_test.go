package apitypes

import (
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// A method name that one caller makes up at run time does not hide the constant name of the next caller, and a
// package outside the plugins serves no method of a plugin.
func TestListServedMethods_ReadsTheNamedCallerAfterAnUnnamedOne(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"sdk/server/server.go": `package server

func Handle[Req any, Res any](mux any, method string, fn func(Req) Res) {}
`,
		"plugins/shelf/backend/handlers.go": `package backend

import "fixture/sdk/server"

type ShelveRequest struct {
	Title string ` + "`json:\"title\"`" + `
}

type ShelveResponse struct {
	Shelved bool ` + "`json:\"shelved\"`" + `
}

func pickName() string { return "shelf.pick" }

func serve(mux any, name string) { server.Handle[ShelveRequest, ShelveResponse](mux, name, nil) }

func Register(mux any) {
	serve(mux, pickName())
	serve(mux, "shelf.shelve")
}
`,
		"outside/outside.go": `package outside

import "fixture/sdk/server"

func Register(mux any) {
	server.Handle[int, int](mux, "outside.count", nil)
}
`,
	})
	l := layout{root: dir, modulePath: "fixture/", serverPath: "fixture/sdk/server"}
	served, findings := listServedMethods(load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./..."), l)
	if plugins := slices.Sorted(maps.Keys(served)); !slices.Equal(plugins, []string{"shelf"}) {
		t.Fatalf("served plugins = %q, want [shelf]", plugins)
	}
	if methods := served["shelf"]; len(methods) != 1 || methods[0].name != "shelf.shelve" {
		t.Errorf("served shelf methods = %+v, want shelf.shelve", methods)
	}
	if len(findings) != 1 {
		t.Errorf("findings = %+v, want the one of the name made up at run time", findings)
	}
}

func TestCompareStrings_AcceptsTheSameSingleValueOnBothSides(t *testing.T) {
	var findings []string
	compareStrings(&findings, "status", shape{Kind: kindString, Values: []string{"open"}}, shape{Kind: kindString, Values: []string{"open"}})
	if len(findings) != 0 {
		t.Errorf("findings = %q, want none", findings)
	}
}

func TestShapeBuilder_DescribesANamedNumberAsANumber(t *testing.T) {
	count := types.NewNamed(types.NewTypeName(token.NoPos, types.NewPackage("fixture/shelf", "shelf"), "Count", nil), types.Typ[types.Int], nil)
	if got := (shapeBuilder{}).getShape(count, nil); got.Kind != kindNumber {
		t.Errorf("getShape(Count) = %+v, want a number", got)
	}
}

func TestShapeBuilder_DescribesAnUnsafePointerAsOther(t *testing.T) {
	if got := (shapeBuilder{}).getShape(types.Typ[types.UnsafePointer], nil); got.Kind != kindOther {
		t.Errorf("getShape(unsafe.Pointer) = %+v, want other", got)
	}
}

func TestShapeBuilder_DescribesAListOfObjectsAsAnArray(t *testing.T) {
	title := types.NewField(token.NoPos, nil, "Title", types.Typ[types.String], false)
	book := types.NewStruct([]*types.Var{title}, []string{`json:"title"`})
	got := (shapeBuilder{}).getShape(types.NewSlice(book), nil)
	if got.Kind != kindArray || got.Element == nil || got.Element.Kind != kindObject {
		t.Errorf("getShape([]Book) = %+v, want an array of objects", got)
	}
}

// The check serves no method for a call with too few arguments or type arguments, for a Handle of another package or for
// a name that reaches no constant, and serves one whose name passes through six functions; a finding names its place
// relative to the root, or by its full path when the root is not absolute.
func TestListServedMethods_ReadsOnlyTheCallsThatNameAMethod(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"sdk/server/server.go": `package server

func Handle[Req, Res any](mux any, rest ...any) {}

func Stream[Res any](mux any, method string) {}
`,
		"plugins/shelf/backend/calls.go": `package backend

import (
	"errors"

	"fixture/sdk/server"
)

type CountRequest struct{}

type CountResponse struct{}

func Handle[Req, Res any](mux any, method string) {}

func forward(mux any, names ...any) { server.Handle[CountRequest, CountResponse](mux, names...) }

func pass6(mux any, name any) { server.Handle[CountRequest, CountResponse](mux, name) }
func pass5(mux any, name any) { pass6(mux, name) }
func pass4(mux any, name any) { pass5(mux, name) }
func pass3(mux any, name any) { pass4(mux, name) }
func pass2(mux any, name any) { pass3(mux, name) }
func pass1(mux any, name any) { pass2(mux, name) }

func Register(mux any) {
	server.Handle[CountRequest, CountResponse](mux)
	server.Handle[CountRequest, CountResponse](mux, "shelf.count")
	server.Handle[CountRequest, CountResponse](mux, 5)
	server.Stream[CountResponse](mux, "shelf.watch")
	Handle[CountRequest, CountResponse](mux, "shelf.local")
	forward(mux)
	forward(mux, "shelf.forwarded")
	pass1(mux, "shelf.deep")
	_ = errors.New("shelf is full").Error()
}
`,
	})
	root := getRealDir(t, dir)
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	served, findings := listServedMethods(pkgs, layout{root: root, modulePath: "fixture/", serverPath: "fixture/sdk/server"})
	var names []string
	for _, one := range served["shelf"] {
		names = append(names, one.name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"shelf.count", "shelf.deep", "shelf.forwarded"}) {
		t.Errorf("served shelf methods = %q, want [shelf.count shelf.deep shelf.forwarded]", names)
	}
	want := []finding{{place: "plugins/shelf/backend/calls.go:27", text: "the backend serves a method the check cannot name: the method is not a constant string"}}
	if !slices.Equal(findings, want) {
		t.Errorf("findings = %+v, want %+v", findings, want)
	}
	_, unrooted := listServedMethods(pkgs, layout{root: "", modulePath: "fixture/", serverPath: "fixture/sdk/server"})
	if len(unrooted) != 1 || unrooted[0].place != filepath.Join(root, "plugins/shelf/backend/calls.go")+":27" {
		t.Errorf("findings without a root = %+v, want the one at the full path of calls.go:27", unrooted)
	}
}

func TestRunAPITypes_SortsTheFindingsByPlaceAndText(t *testing.T) {
	dir := load.WriteTreeFixture(t, listPlantedFiles())
	l := layout{root: getRealDir(t, dir), modulePath: "fixture/", serverPath: "fixture/libs/plugin/sdk-go/server", phoneDir: "apps/phone/ui"}
	findings, _ := runAPITypes(t, load.LoadFixture(t, dir), l)
	isSorted := slices.IsSortedFunc(findings, func(a, b finding) int {
		if a.place != b.place {
			return strings.Compare(a.place, b.place)
		}
		return strings.Compare(a.text, b.text)
	})
	if len(findings) < 2 || !isSorted {
		t.Errorf("findings = %+v, want them sorted by place and then by text", findings)
	}
}

func TestShapeBuilder_SortsTheValuesOfAnEnumeration(t *testing.T) {
	pkg := types.NewPackage("fixture/shelf", "shelf")
	status := types.NewNamed(types.NewTypeName(token.NoPos, pkg, "Status", nil), types.Typ[types.String], nil)
	pkg.Scope().Insert(status.Obj())
	pkg.Scope().Insert(types.NewConst(token.NoPos, pkg, "Archived", status, constant.MakeString("read")))
	pkg.Scope().Insert(types.NewConst(token.NoPos, pkg, "Borrowed", status, constant.MakeString("lent")))
	if got := (shapeBuilder{}).getShape(status, nil); !slices.Equal(got.Values, []string{"lent", "read"}) {
		t.Errorf("getShape(Status).Values = %q, want [lent read]", got.Values)
	}
}

func TestShapeBuilder_FollowsAnAliasOfAPointer(t *testing.T) {
	pkg := types.NewPackage("fixture/shelf", "shelf")
	title := types.NewField(token.NoPos, pkg, "Title", types.Typ[types.String], false)
	book := types.NewNamed(types.NewTypeName(token.NoPos, pkg, "Book", nil), types.NewStruct([]*types.Var{title}, []string{`json:"title"`}), nil)
	alias := types.NewAlias(types.NewTypeName(token.NoPos, pkg, "BookRef", nil), types.NewPointer(book))
	if got := (shapeBuilder{}).getShape(alias, nil); got.Kind != kindObject {
		t.Errorf("getShape(BookRef) = %+v, want an object", got)
	}
}

func TestShapeBuilder_KeepsAnObjectTaggedAsAString(t *testing.T) {
	pkg := types.NewPackage("fixture/shelf", "shelf")
	title := types.NewField(token.NoPos, pkg, "Title", types.Typ[types.String], false)
	book := types.NewStruct([]*types.Var{title}, []string{`json:"title"`})
	field := types.NewField(token.NoPos, pkg, "Book", book, false)
	got := (shapeBuilder{}).getShape(types.NewStruct([]*types.Var{field}, []string{`json:"book,string"`}), nil)
	if got.Fields["book"].Shape.Kind != kindObject {
		t.Errorf("the shape of book = %+v, want an object", got.Fields["book"].Shape)
	}
}
