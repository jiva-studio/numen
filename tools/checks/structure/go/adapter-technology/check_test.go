// Package adaptertechnology is the check `go/adapter-technology`, run on the tree with the planted violations that prove it.
package adaptertechnology

import (
	"go/token"
	"go/types"
	"os"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// A technology package gives access to something outside the process: the file system, the network, a child
// process, a database, the operating system, a device or a vendor SDK. The standard time package is not one,
// because reading the clock is a technology only for the clock adapter, which the exceptions list names.
// Third-party packages count, except the ones that only compute.
func TestTechnologyImportRule_NamesWhatReachesOutsideTheProcess(t *testing.T) {
	for path, want := range map[string]bool{
		"os": true, "crypto/rand": true, "os/exec": true, "io/fs": true, "net/http": true, "net": true, "database/sql": true,
		"golang.org/x/sys/unix": true, "github.com/rjeczalik/notify": true, "modernc.org/sqlite": true,
		"time": false, "io": false, "context": false, "sync": false, "encoding/json": false, "path/filepath": false,
		"golang.org/x/sync/errgroup": false, "github.com/jiva-studio/numen/libs/shared/note/domain": false,
	} {
		if got := load.IsTechnologyImport(path); got != want {
			t.Errorf("%s is a technology: %v, want %v", path, got, want)
		}
	}
}

// A package of internal/adapter/, adapter/index, adapter/settings or one that implements a port, and calls no use
// case, is a driven adapter and calls a technology, a function or a method of a package that reaches outside
// the process; one that holds
// callbacks, or imports a technology package only for its types, is a seam written as an adapter. A
// package of internal/adapter/ that calls a use case is a driving adapter in the wrong folder.
func TestTechnologyRule_RejectsAnAdapterThatCallsNoTechnology(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"usecase/find/find.go":               "package find\n\nfunc Execute() {}\n",
		"port/storeport/store.go":            "package storeport\n\ntype Store interface{ Save() }\n",
		"adapter/blob/blob.go":               "package blob\n\ntype Blob struct{}\n\nfunc (Blob) Save() {}\n",
		"adapter/window/route/route.go":      "package route\n\ntype Route struct{ OnCall func() }\n",
		"adapter/window/window.go":           "package window\n\nimport \"fixture/usecase/find\"\n\nfunc Show() { find.Execute() }\n",
		"adapter/index/disk/disk.go":         "package disk\n\nimport \"os\"\n\nfunc Read() ([]byte, error) { return os.ReadFile(\"x\") }\n",
		"adapter/index/file/file.go":         "package file\n\nimport \"os\"\n\nfunc Close(f *os.File) error { return f.Close() }\n",
		"adapter/index/hook/hook.go":         "package hook\n\ntype Hook struct{ OnChange func() }\n",
		"adapter/index/typeonly/typeonly.go": "package typeonly\n\nimport \"net/http\"\n\nfunc New() http.Handler { return nil }\n\nvar _ = http.HandlerFunc(nil)\n",
		"adapter/index/convert/convert.go":   "package convert\n\nimport \"os\"\n\ntype Mode = os.FileMode\n\nfunc Wrap(m uint32) Mode { return os.FileMode(m) }\n",
		"internal/adapter/host/host.go":      "package host\n\nimport \"fixture/usecase/find\"\n\nfunc Serve() { find.Execute() }\n",
	})
	found, driven := getAdapterTechnologyFindings(load.LoadFixture(t, dir), "fixture", map[string]string{})
	want := []string{
		"adapter/blob is a driven adapter that calls no technology: it holds callbacks or names types, it integrates nothing",
		"adapter/index/convert is a driven adapter that calls no technology: it holds callbacks or names types, it integrates nothing",
		"adapter/index/hook is a driven adapter that calls no technology: it holds callbacks or names types, it integrates nothing",
		"adapter/index/typeonly is a driven adapter that calls no technology: it holds callbacks or names types, it integrates nothing",
		"internal/adapter/host calls a use case: a driving adapter lives under adapter/",
	}
	if !slices.Equal(found, want) {
		t.Errorf("the rule rejects %v, want %v", found, want)
	}
	if driven != 6 {
		t.Errorf("%d driven adapters read, want 6", driven)
	}
}

func TestDrivenAdaptersCallATechnology(t *testing.T) {
	if testing.Short() {
		t.Skip("loads and type-checks the modules of the workspace")
	}
	for _, platform := range load.ListShippedPlatforms() {
		t.Run(platform.GOOS+"/"+platform.GOARCH, func(t *testing.T) {
			checkDrivenAdaptersCallATechnology(t, load.LoadWorkspaceFor(t, platform, "libs/core/kernel"))
		})
	}
}

// The check loads the kernel once per shipped platform and reads the dependencies from their source, so it compiles
// none of them for a platform.
func TestPlatformLoad_TypeChecksTheDependenciesFromSource(t *testing.T) {
	if testing.Short() {
		t.Skip("loads and type-checks a module of the workspace")
	}
	workspace := load.LoadWorkspaceFor(t, load.Platform{GOOS: "windows", GOARCH: "amd64"}, "libs/shared/pathscope")
	read := 0
	for _, pkgs := range workspace {
		for _, pkg := range pkgs {
			for path, dependency := range pkg.Imports {
				read++
				if dependency.TypesInfo == nil {
					t.Errorf("%s reads %s from its export data, not from its source", pkg.PkgPath, path)
				}
			}
		}
	}
	if read == 0 {
		t.Fatal("no import read: the load is checked against nothing")
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}

// The libraries that frame the wire are no technology a call reaches outside the process through.
func TestTechnologyCallRule_ExcludesTheWireFraming(t *testing.T) {
	for path, want := range map[string]bool{
		"connectrpc.com/connect": false, "google.golang.org/protobuf/proto": false,
		"os": true, "net/http": true, "modernc.org/sqlite": true, "time": false,
	} {
		if got := isTechnologyCall(path); got != want {
			t.Errorf("a call into %s reaches outside the process: %v, want %v", path, got, want)
		}
	}
}

// A call through a generated Connect client is a call across a process boundary: the constructor and the methods
// of a client declared in a *connect.go file count, a call of the connect.Client type counts, and naming a client
// type, building a request or calling the server side of the generated code does not.
func TestTechnologyCallRule_CountsGeneratedConnectClientCalls(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"gen/svcconnect/svc.connect.go": "package svcconnect\n\ntype SvcClient interface{ Ping() }\n\ntype svcClient struct{}\n\n" +
			"func (*svcClient) Ping() {}\n\nfunc NewSvcClient() SvcClient { return &svcClient{} }\n\n" +
			"type SvcHandler struct{}\n\nfunc (SvcHandler) Serve() {}\n\nfunc NewSvcHandler() SvcHandler { return SvcHandler{} }\n",
		"adapter/index/calls/calls.go":   "package calls\n\nimport \"fixture/gen/svcconnect\"\n\nfunc Ping() { svcconnect.NewSvcClient().Ping() }\n",
		"adapter/index/method/method.go": "package method\n\nimport \"fixture/gen/svcconnect\"\n\nfunc Ping(c svcconnect.SvcClient) { c.Ping() }\n",
		"adapter/index/named/named.go":   "package named\n\nimport \"fixture/gen/svcconnect\"\n\ntype Named struct{ Client svcconnect.SvcClient }\n",
		"adapter/index/server/server.go": "package server\n\nimport \"fixture/gen/svcconnect\"\n\nfunc Serve() { svcconnect.NewSvcHandler().Serve() }\n",
		"adapter/index/ctor/ctor.go":     "package ctor\n\nimport \"fixture/gen/svcconnect\"\n\nvar _ = svcconnect.NewSvcClient\n",
	})
	found, _ := getAdapterTechnologyFindings(load.LoadFixture(t, dir), "fixture", map[string]string{})
	want := []string{
		"adapter/index/ctor is a driven adapter that calls no technology: it holds callbacks or names types, it integrates nothing",
		"adapter/index/named is a driven adapter that calls no technology: it holds callbacks or names types, it integrates nothing",
		"adapter/index/server is a driven adapter that calls no technology: it holds callbacks or names types, it integrates nothing",
	}
	if !slices.Equal(found, want) {
		t.Errorf("the rule rejects %v, want %v", found, want)
	}
}

func TestConnectClientCallRule_ReadsTheClientTypeOfTheLibrary(t *testing.T) {
	library := types.NewPackage("connectrpc.com/connect", "connect")
	fset := token.NewFileSet()
	method := func(receiver string) *types.Func {
		recv := types.NewVar(token.NoPos, library, "c", types.NewPointer(types.NewNamed(types.NewTypeName(token.NoPos, library, receiver, nil), types.NewStruct(nil, nil), nil)))
		return types.NewFunc(token.NoPos, library, "CallUnary", types.NewSignatureType(recv, nil, nil, nil, nil, false))
	}
	function := types.NewFunc(token.NoPos, library, "NewRequest", types.NewSignatureType(nil, nil, nil, nil, nil, false))
	for name, tc := range map[string]struct {
		fn   *types.Func
		want bool
	}{"a method of Client": {method("Client"), true}, "a method of another type": {method("Request"), false}, "a function": {function, false}} {
		if got := isConnectClientCall(fset, tc.fn); got != tc.want {
			t.Errorf("%s is a client call: %v, want %v", name, got, tc.want)
		}
	}
}

// The rule is decided per shipped platform: an adapter that calls a technology only in the files of one platform
// calls nothing on the others.
func TestTechnologyRule_DecidesPerPlatform(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"adapter/index/recycle/recycle.go":         "package recycle\n\nfunc Empty() error { return empty() }\n",
		"adapter/index/recycle/recycle_windows.go": "package recycle\n\nimport \"os\"\n\nfunc empty() error { return os.Remove(\"bin\") }\n",
		"adapter/index/recycle/recycle_other.go":   "//go:build !windows\n\npackage recycle\n\nfunc empty() error { return nil }\n",
	})
	for _, platform := range load.ListShippedPlatforms() {
		found, driven := getAdapterTechnologyFindings(load.LoadFixtureFor(t, dir, platform), "fixture", map[string]string{})
		var want []string
		if platform.GOOS != "windows" {
			want = []string{"adapter/index/recycle is a driven adapter that calls no technology: it holds callbacks or names types, it integrates nothing"}
		}
		if !slices.Equal(found, want) || driven != 1 {
			t.Errorf("on %s/%s the rule rejects %v of %d driven adapters, want %v of 1", platform.GOOS, platform.GOARCH, found, driven, want)
		}
	}
}

// A package of an adapter family that a sibling imports is an adapter too and has to call a technology.
func TestTechnologyRule_RejectsAPackageItsFamilyImports(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"internal/adapter/pl/lease/lease.go": "package lease\n\ntype Lease struct{ Release func() }\n",
		"internal/adapter/pl/user/user.go": "package user\n\nimport (\n\t\"os\"\n\n\t\"fixture/internal/adapter/pl/lease\"\n)\n\n" +
			"func Use(l lease.Lease) { _, _ = l, os.Getpid() }\n",
	})
	found, _ := getAdapterTechnologyFindings(load.LoadFixture(t, dir), "fixture", map[string]string{})
	want := []string{"internal/adapter/pl/lease is a driven adapter that calls no technology: it holds callbacks or names types, it integrates nothing"}
	if !slices.Equal(found, want) {
		t.Errorf("the rule rejects %v, want %v", found, want)
	}
}

// A package that names a port a use case package declares is not driving, and implementing that port makes it driven.
func TestTechnologyRule_ReadsAPortADeclaredByAUseCase(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"usecase/find/find.go": "package find\n\ntype Cache interface{ Get() string }\n\ntype Find struct{ cache Cache }\n\nfunc New(c Cache) *Find { return &Find{cache: c} }\n",
		"adapter/blob/blob.go": "package blob\n\ntype Blob struct{}\n\nfunc (Blob) Get() string { return \"\" }\n",
		"internal/adapter/disk/d.go": "package disk\n\nimport (\n\t\"os\"\n\n\t\"fixture/usecase/find\"\n)\n\ntype Disk struct{}\n\n" +
			"func (Disk) Get() string { _, _ = os.Getwd(); return \"\" }\n\nvar _ find.Cache = Disk{}\n",
	})
	found, driven := getAdapterTechnologyFindings(load.LoadFixture(t, dir), "fixture", map[string]string{})
	want := []string{"adapter/blob is a driven adapter that calls no technology: it holds callbacks or names types, it integrates nothing"}
	if !slices.Equal(found, want) || driven != 2 {
		t.Errorf("the rule rejects %v of %d driven adapters, want %v of 2", found, driven, want)
	}
}
