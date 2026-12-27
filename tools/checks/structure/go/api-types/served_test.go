package apitypes

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func listMethodNames(methods []servedMethod) []string {
	var names []string
	for _, one := range methods {
		names = append(names, one.name)
	}
	slices.Sort(names)
	return names
}

// A method name that one caller makes up at run time does not hide the constant name of the next caller, and a
// package outside the plugins serves no method of a plugin.
func TestListServedMethods_ReadsTheNamedCallerAfterAnUnnamedOne(t *testing.T) {
	dir := getRealDir(t, load.WriteFiles(t, map[string]string{
		"sdk/server/server.go": `package server

func Handle[Req any, Res any](mux any, method string, fn func(Req) Res) {}

func Stream[Req any, Res any](mux any, method string, fn func(Req) Res) {}

func Describe[Req any, Res any](mux any, method string, fn func(Req) Res) {}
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
	name := "shelf.local"
	serve(mux, name)
	serve(mux, "shelf.shelve")
	server.Stream[ShelveRequest, ShelveResponse](mux, "shelf.watch", nil)
	server.Describe[ShelveRequest, ShelveResponse](mux, "shelf.describe", nil)
}
`,
		"outside/outside.go": `package outside

import "fixture/sdk/server"

func Register(mux any) {
	server.Handle[int, int](mux, "outside.count", nil)
}
`,
	}))
	l := layout{root: dir, modulePath: "fixture/", serverPath: "fixture/sdk/server"}
	served, findings := listServedMethods(load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./..."), l)
	if plugins := slices.Sorted(maps.Keys(served)); !slices.Equal(plugins, []string{"shelf"}) {
		t.Fatalf("served plugins = %q, want [shelf]", plugins)
	}
	if names := listMethodNames(served["shelf"]); !slices.Equal(names, []string{"shelf.shelve", "shelf.watch"}) {
		t.Errorf("served shelf methods = %q, want [shelf.shelve shelf.watch]", names)
	}
	want := []finding{
		{place: "plugins/shelf/backend/handlers.go:18", text: "the backend serves a method the check cannot name: the method is not a constant string"},
		{place: "plugins/shelf/backend/handlers.go:20", text: "the backend serves a method the check cannot name: the method is not a constant string"},
	}
	if !slices.Equal(findings, want) {
		t.Errorf("findings = %+v, want %+v", findings, want)
	}
}

// The check serves no method for a call with too few arguments or type arguments, for a Handle of another package or for
// a name that reaches no constant. It serves one whose name passes through six functions, with the types bound on the
// way, and a seventh function is a finding. A finding names its place relative to the root, or by its full path when the
// root is not absolute.
func TestListServedMethods_ReadsOnlyTheCallsThatNameAMethod(t *testing.T) {
	dir := getRealDir(t, load.WriteFiles(t, map[string]string{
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

func pass6[Req, Res any](mux any, name any) { server.Handle[Req, Res](mux, name) }
func pass5[Req any](mux any, name any)      { pass6[Req, CountResponse](mux, name) }
func pass4(mux any, name any)               { pass5[CountRequest](mux, name) }
func pass3(mux any, name any)               { pass4(mux, name) }
func pass2(mux any, name any)               { pass3(mux, name) }
func pass1(mux any, name any)               { pass2(mux, name) }
func pass0(mux any, name any)               { pass1(mux, name) }

func Register(mux any) {
	server.Handle[CountRequest, CountResponse](mux)
	server.Handle[CountRequest, CountResponse](mux, "shelf.count")
	server.Handle[CountRequest, CountResponse](mux, 5)
	server.Stream[CountResponse](mux, "shelf.watch")
	Handle[CountRequest, CountResponse](mux, "shelf.local")
	forward(mux)
	forward(mux, "shelf.forwarded")
	(pass1)(mux, "shelf.deep")
	pass0(mux, "shelf.tooDeep")
	_ = errors.New("shelf is full").Error()
}
`,
	}))
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	served, findings := listServedMethods(pkgs, layout{root: dir, modulePath: "fixture/", serverPath: "fixture/sdk/server"})
	if names := listMethodNames(served["shelf"]); !slices.Equal(names, []string{"shelf.count", "shelf.deep", "shelf.forwarded"}) {
		t.Errorf("served shelf methods = %q, want [shelf.count shelf.deep shelf.forwarded]", names)
	}
	for _, one := range served["shelf"] {
		if one.request.Kind != kindObject || one.response.Kind != kindObject {
			t.Errorf("%s takes %+v and returns %+v, want two objects", one.name, one.request, one.response)
		}
	}
	want := []finding{
		{place: "plugins/shelf/backend/calls.go:23", text: "the backend serves a method the check cannot name: the method passes through too many functions"},
		{place: "plugins/shelf/backend/calls.go:28", text: "the backend serves a method the check cannot name: the method is not a constant string"},
	}
	if !slices.Equal(findings, want) {
		t.Errorf("findings = %+v, want %+v", findings, want)
	}
	_, unrooted := listServedMethods(pkgs, layout{root: "", modulePath: "fixture/", serverPath: "fixture/sdk/server"})
	if len(unrooted) != 2 || unrooted[1].place != filepath.Join(dir, "plugins/shelf/backend/calls.go")+":28" {
		t.Errorf("findings without a root = %+v, want the second at the full path of calls.go:28", unrooted)
	}
}
