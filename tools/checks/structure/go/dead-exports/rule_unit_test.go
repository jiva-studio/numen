package deadexports

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func TestDeadExportsHelperPredicates(t *testing.T) {
	// getContainerKey
	for _, tc := range []struct {
		key, want string
	}{
		{"go:mod/pkg|Type.Method", "go:mod/pkg|Type"},
		{"ts:pkg|Type.Method", "ts:pkg|Type"},
		{"rpc:Service.Call", ""},
		{"go:mod/pkg", ""},
		{"go:mod/pkg|Func", ""},
	} {
		if got := getContainerKey(tc.key); got != tc.want {
			t.Errorf("getContainerKey(%q) = %q, want %q", tc.key, got, tc.want)
		}
	}

	// isExportedName
	if isExportedName("") || isExportedName("lower") || !isExportedName("Upper") {
		t.Error("isExportedName failed")
	}

	// isTestPath
	for _, tc := range []struct {
		rel  string
		want bool
	}{
		{"libs/a/foo_test.go", true},
		{"libs/a/foo.test.ts", true},
		{"libs/a/foo.spec.ts", true},
		{"libs/a/foo.stories.ts", true},
		{"libs/a/foo.test.mjs", true},
		{"libs/a/foo.d.ts", true},
		{"libs/.hidden/foo.go", true},
		{"libs/servertest/foo.go", true},
		{"libs/testdata/foo.go", true},
		{"libs/testing/foo.go", true},
		{"libs/fixtures/foo.go", true},
		{"libs/e2e/foo.go", true},
		{"libs/node_modules/foo.go", true},
		{"plugins/p/main.go", false},
	} {
		if got := isTestPath(tc.rel); got != tc.want {
			t.Errorf("isTestPath(%q) = %v, want %v", tc.rel, got, tc.want)
		}
	}

	l := layout{
		root:        "/repo",
		modulePath:  "fixture/",
		connectPath: "fixture/protocol/connect",
		sdkGoPath:   "fixture/sdk",
		sdkGoDir:    "sdk",
		protocolDir: "protocol",
		sdkTSDir:    "sdk-ts",
		libraryDirs: []string{"sdk", "sdk-ts"},
	}

	// isSupportPath
	if !l.isSupportPath("sdk/servertest/helper.go") {
		t.Error("isSupportPath(sdk/servertest/helper.go) = false, want true")
	}
	if l.isSupportPath("sdk/servertest/helper_test.go") {
		t.Error("isSupportPath(_test.go) = true, want false")
	}
	if l.isSupportPath("sdk/servertest/README.md") {
		t.Error("isSupportPath(non-go) = true, want false")
	}
	if l.isSupportPath("other/servertest/helper.go") {
		t.Error("isSupportPath(outside sdk) = true, want false")
	}
	if l.isSupportPath("sdk/server/helper.go") {
		t.Error("isSupportPath(non-test dir) = true, want false")
	}

	// isSupportKey
	if !l.isSupportKey("go:fixture/sdk/servertest|New") {
		t.Error("isSupportKey(valid) = false, want true")
	}
	if l.isSupportKey("ts:fixture/sdk/servertest|New") {
		t.Error("isSupportKey(ts) = true, want false")
	}
	if l.isSupportKey("go:fixture/sdk/servertest") {
		t.Error("isSupportKey(no bar) = true, want false")
	}
	if l.isSupportKey("go:fixture/other/servertest|New") {
		t.Error("isSupportKey(outside sdk) = true, want false")
	}
	if l.isSupportKey("go:fixture/sdk/server|New") {
		t.Error("isSupportKey(non-test segment) = true, want false")
	}

	// classify
	for _, tc := range []struct {
		rel      string
		wantKind place
		wantName string
	}{
		{"", placeNone, ""},
		{"sdk/servertest/h.go", placeSupport, ""},
		{"protocol/a.go", placeNone, ""},
		{"plugins/p/a_test.go", placeNone, ""},
		{"sdk/a.go", placeLibrary, ""},
		{"plugins/p", placeNone, ""},
		{"plugins/p/main.go", placeConsumer, "plugin p"},
		{"apps/desktop/main.go", placeConsumer, "app desktop"},
		{"libs/core/pkg/file.go", placeConsumer, "package libs/core/pkg"},
		{"tools/a/b.go", placeNone, ""},
	} {
		kind, name := l.classify(tc.rel)
		if kind != tc.wantKind || name != tc.wantName {
			t.Errorf("classify(%q) = (%v, %q), want (%v, %q)", tc.rel, kind, name, tc.wantKind, tc.wantName)
		}
	}

	// consumerGraph edge / container / self-edge guards
	g := consumerGraph{
		consumers: map[string]map[string]bool{},
		users:     map[string]map[string]bool{},
	}
	g.addEdge("", "u")
	g.addEdge("t", "")
	g.addEdge("same", "same")
	if len(g.users) != 0 {
		t.Errorf("addEdge should ignore empty/self edges, got %v", g.users)
	}
	g.addContainer("go:fixture/sdk|Type.Method")
	if !g.users["go:fixture/sdk|Type"]["go:fixture/sdk|Type.Method"] {
		t.Error("addContainer did not link container to member")
	}
	g.addPart(usage{
		uses:  []use{{target: "go:fixture/sdk|A.M", file: "plugins/p/main.go", user: "go:fixture/plugins/p|U.F"}},
		edges: [][2]string{{"go:fixture/sdk|B.M", "go:fixture/sdk|A.M"}},
	}, l)
	for g.addReachedConsumers() {
	}
	if !g.consumers["go:fixture/sdk|B"]["plugin p"] {
		t.Error("consumer did not propagate through edge and container")
	}

	// getGoDeclKey on nil and "_"
	if got := getGoDeclKey(&packages.Package{PkgPath: "fixture/sdk"}, nil); got != "" {
		t.Errorf("getGoDeclKey(nil) = %q, want empty", got)
	}
	if got := getGoDeclKey(&packages.Package{PkgPath: "fixture/sdk"}, ast.NewIdent("_")); got != "" {
		t.Errorf("getGoDeclKey(_) = %q, want empty", got)
	}
}

func TestCollectGoUsageCoversDispatchInterfacesRPCsAndTests(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"protocol/connect/connect.go": `package connect

type NoteServiceClient interface {
	Read() error
}

type helperServiceClient interface {
	Skip()
}

type NotAnInterface int
const Marker = 1
`,
		"sdk/internal/priv/priv.go": `package priv
func Hidden() {}
`,
		"sdk/core/core.go": `package core

import "fixture/protocol/connect"

type Runner interface {
	Run()
}

type Empty interface{}

type Impl struct{}
func (*Impl) Run() {}
func (Impl) Unused() {}

type Alias = Impl
type Generic[T any] struct{}

func NewImpl() *Impl { return &Impl{} }
func helper() {}

func CallRPC(c connect.NoteServiceClient) error {
	return c.Read()
}
`,
		"sdk/servertest/servertest.go": `package servertest

import "fixture/sdk/core"

func NewHarness() *core.Impl { return core.NewImpl() }
`,
		"plugins/demo/demo.go": `package demo

import "fixture/sdk/core"

type LocalRunner interface {
	Run()
}

type LocalEmpty interface{}

var UsedVar = core.NewImpl()

type UsedType struct {
	r LocalRunner
}

func Execute(r LocalRunner) {
	r.Run()
	_ = UsedVar
	_ = UsedType{r: r}
}
`,
		"plugins/demo/demo_test.go": `package demo

import (
	"testing"
	"fixture/sdk/servertest"
)

func TestDemo(t *testing.T) {
	_ = servertest.NewHarness()
}
`,
	})
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	// Also append a nil-Types package to test guards in collectModuleUsage / collectTestUses.
	pkgs = append(pkgs, &packages.Package{PkgPath: "fixture/broken", Types: nil})

	l := layout{
		root:        getRealDir(t, dir),
		modulePath:  "fixture/",
		connectPath: "fixture/protocol/connect",
		sdkGoPath:   "fixture/sdk",
		sdkGoDir:    "sdk",
		protocolDir: "protocol",
		libraryDirs: []string{"sdk"},
	}

	got := collectGoUsage([][]*packages.Package{pkgs}, l)

	itemKeys := make([]string, len(got.items))
	for i, one := range got.items {
		itemKeys[i] = one.Key
	}
	if !slices.Contains(itemKeys, "rpc:NoteService.Read") {
		t.Errorf("missing RPC item rpc:NoteService.Read in %v", itemKeys)
	}
	if slices.Contains(itemKeys, "go:fixture/sdk/internal/priv|Hidden") {
		t.Errorf("internal SDK package should not be listed in %v", itemKeys)
	}
	if slices.Contains(itemKeys, "go:fixture/sdk/core|helper") {
		t.Errorf("unexported SDK func should not be listed in %v", itemKeys)
	}
	if len(got.testUses) == 0 {
		t.Error("expected testUses to record servertest.NewHarness from demo_test.go")
	}
	if len(got.edges) == 0 {
		t.Error("expected dispatch and own-interface edges")
	}

	// Verify getGoTargetKey on nil, non-func in connectPath, outside sdkGoPath, local var.
	if k := l.getGoTargetKey(nil); k != "" {
		t.Errorf("getGoTargetKey(nil) = %q", k)
	}
	connPkg := types.NewPackage(l.connectPath, "connect")
	if k := l.getGoTargetKey(types.NewVar(token.NoPos, connPkg, "X", types.Typ[types.Int])); k != "" {
		t.Errorf("getGoTargetKey(connect var) = %q", k)
	}
	outPkg := types.NewPackage("other/pkg", "pkg")
	if k := l.getGoTargetKey(types.NewFunc(token.NoPos, outPkg, "F", types.NewSignatureType(nil, nil, nil, nil, nil, false))); k != "" {
		t.Errorf("getGoTargetKey(outside sdk) = %q", k)
	}
	// getRelative on unrelated path returns "".
	if rel := l.getRelative("relative/only"); rel != "" {
		t.Errorf("getRelative(relative) = %q, want empty", rel)
	}
}
