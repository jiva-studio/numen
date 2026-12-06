package deadexports

import (
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func TestDeadExportsGoUsageMutationSurvivors(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"protocol/connect/client.go": `package connect

type SampleServiceClient interface {
	Ping()
}

type hiddenServiceClient interface {
	Secret()
}

type NotAClient interface {
	Other()
}

type StructServiceClient struct{}
`,
		"sdk/base/base.go": `package base

type Runner interface {
	Run()
}

type Empty interface{}

type BaseImpl struct{}

func (BaseImpl) Run() {}

type PtrImpl struct{}

func (*PtrImpl) Run() {}

type Generic[T any] struct{}

type Alias = BaseImpl

func GenericFn[T any](v T) T { return v }
`,
		"sdk/extra/extra.go": `package extra

import "fixture/sdk/base"

func unexportedFirst() {}

func ExportedAfterUnexported() {
	_ = base.GenericFn[int](1)
}

type ExtraRunner struct{}

func (*ExtraRunner) Run() {}

var _, ExportedVar = 1, ExportedAfterUnexported

type WrapType struct {
	R base.Runner
}
`,
		"sdk/servertest/support.go": `package servertest

import "fixture/sdk/base"

func SupportHelper() {
	_ = base.BaseImpl{}
}
`,
		"plugins/demo/main.go": `package demo

import (
	"fixture/protocol/connect"
	"fixture/sdk/base"
	"fixture/sdk/extra"
)

type LocalRunner interface {
	Run()
}

type LocalEmpty interface{}

func UseAll(c connect.SampleServiceClient, r LocalRunner) {
	c.Ping()
	r.Run()
	extra.ExportedAfterUnexported()
	var _ = extra.WrapType{}
	var _ = base.PtrImpl{}
}
`,
		"plugins/demo/main_test.go": `package demo

import "fixture/sdk/servertest"

func TestSupport() {
	servertest.SupportHelper()
	servertest.SupportHelper()
}
`,
		"plugins/noiface/main.go": `package noiface

func Plain() {}
`,
	})

	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	l := layout{
		root:        dir,
		modulePath:  "fixture/",
		connectPath: "fixture/protocol/connect",
		sdkGoPath:   "fixture/sdk",
		sdkGoDir:    "sdk",
		protocolDir: "protocol",
		sdkTSDir:    "sdk-ts",
		libraryDirs: []string{"sdk", "sdk-ts"},
	}

	// Put nil-Types packages BEFORE real ones to exercise continue vs break.
	nilProd := &packages.Package{PkgPath: "fixture/nilprod"}
	nilTest := &packages.Package{ID: "fixture/niltest [fixture/niltest.test]", PkgPath: "fixture/niltest"}
	withNil := append([]*packages.Package{nilProd, nilTest}, pkgs...)

	got := collectGoUsage([][]*packages.Package{withNil, pkgs}, l)

	// Verify RPC item from SampleServiceClient only (not hiddenServiceClient, NotAClient, StructServiceClient).
	rpcKeys := map[string]bool{}
	itemCounts := map[string]int{}
	for _, it := range got.items {
		itemCounts[it.Key]++
		if itemCounts[it.Key] > 1 {
			t.Errorf("duplicate item %s", it.Key)
		}
		if it.Key == "rpc:SampleService.Ping" {
			rpcKeys[it.Key] = true
		}
		if it.Key == "rpc:hiddenService.Secret" || it.Key == "rpc:NotAClient.Other" {
			t.Errorf("unexpected RPC item %s", it.Key)
		}
	}
	if !rpcKeys["rpc:SampleService.Ping"] {
		t.Fatalf("missing rpc:SampleService.Ping in items: %+v", got.items)
	}
	if itemCounts["go:fixture/sdk/extra|ExportedAfterUnexported"] != 1 {
		t.Fatalf("missing ExportedAfterUnexported in items")
	}

	// Verify dispatch edges include BaseImpl.Run, PtrImpl.Run, ExtraRunner.Run -> base.Runner.Run.
	hasEdge := func(from, to string) bool {
		for _, e := range got.edges {
			if e[0] == from && e[1] == to {
				return true
			}
		}
		return false
	}
	if !hasEdge("go:fixture/sdk/base|BaseImpl.Run", "go:fixture/sdk/base|Runner.Run") {
		t.Errorf("missing value-receiver dispatch edge in %+v", got.edges)
	}
	if !hasEdge("go:fixture/sdk/base|PtrImpl.Run", "go:fixture/sdk/base|Runner.Run") {
		t.Errorf("missing pointer-receiver dispatch edge in %+v", got.edges)
	}
	if !hasEdge("go:fixture/sdk/extra|ExtraRunner.Run", "go:fixture/sdk/base|Runner.Run") {
		t.Errorf("missing cross-package dispatch edge in %+v", got.edges)
	}
	if !hasEdge("go:fixture/sdk/base|BaseImpl.Run", "go:fixture/plugins/demo|LocalRunner.Run") {
		t.Errorf("missing own-interface edge in %+v", got.edges)
	}

	// Verify uses from TypeSpec and ValueSpec (with leading blank ident) were recorded with proper users.
	hasUse := func(target, user string) bool {
		for _, u := range got.uses {
			if u.target == target && u.user == user {
				return true
			}
		}
		return false
	}
	if !hasUse("go:fixture/sdk/base|Runner", "go:fixture/sdk/extra|WrapType") {
		t.Errorf("missing TypeSpec use for WrapType in %+v", got.uses)
	}
	if !hasUse("go:fixture/sdk/extra|ExportedAfterUnexported", "go:fixture/sdk/extra|ExportedVar") {
		t.Errorf("missing ValueSpec use for ExportedVar in %+v", got.uses)
	}

	// Verify testUses deduplicates repeated calls to support helpers.
	supportUses := 0
	for _, u := range got.testUses {
		if u.target == "go:fixture/sdk/servertest|SupportHelper" {
			supportUses++
		}
	}
	if supportUses != 1 {
		t.Fatalf("supportUses = %d, want 1", supportUses)
	}

	// Symlink resolution in getRelative.
	realFile := filepath.Join(dir, "plugins", "demo", "main.go")
	linkPath := filepath.Join(t.TempDir(), "link.go")
	if err := os.Symlink(realFile, linkPath); err == nil {
		if rel := l.getRelative(linkPath); rel != "plugins/demo/main.go" {
			t.Errorf("getRelative(symlink) = %q, want plugins/demo/main.go", rel)
		}
	}

	// Direct edge cases for getGoTargetKey & getOwnInterfaceMethodKey.
	if got := l.getGoTargetKey(nil); got != "" {
		t.Errorf("getGoTargetKey(nil) = %q, want empty", got)
	}
	outPkg := types.NewPackage("other/pkg", "pkg")
	outFn := types.NewFunc(token.NoPos, outPkg, "F", types.NewSignatureType(nil, nil, nil, nil, nil, false))
	if got := l.getGoTargetKey(outFn); got != "" {
		t.Errorf("getGoTargetKey(outside) = %q, want empty", got)
	}
	if got := l.getOwnInterfaceMethodKey(outFn); got != "" {
		t.Errorf("getOwnInterfaceMethodKey(outside) = %q, want empty", got)
	}
	sdkPkg := types.NewPackage("fixture/sdk/x", "x")
	sdkFn := types.NewFunc(token.NoPos, sdkPkg, "F", types.NewSignatureType(nil, nil, nil, nil, nil, false))
	if got := l.getOwnInterfaceMethodKey(sdkFn); got != "" {
		t.Errorf("getOwnInterfaceMethodKey(sdk) = %q, want empty", got)
	}
	localVar := types.NewVar(token.NoPos, sdkPkg, "v", types.Typ[types.Int])
	if got := l.getGoTargetKey(localVar); got != "" {
		t.Errorf("getGoTargetKey(local var) = %q, want empty", got)
	}
	// Empty ValueSpec returns "".
	if got := getValueSpecUser(nil, &ast.ValueSpec{}); got != "" {
		t.Errorf("getValueSpecUser(empty) = %q, want empty", got)
	}
}

func TestDeadExportsRuleMutationSurvivors(t *testing.T) {
	// getContainerKey boundary checks (bar == 0, dot == 0, non-go/ts prefix).
	if got := getContainerKey("|Type.Method"); got != "" {
		t.Errorf("getContainerKey(|Type.Method) = %q, want empty", got)
	}
	if got := getContainerKey("go:pkg|.Method"); got != "go:pkg|" {
		t.Errorf("getContainerKey(go:pkg|.Method) = %q, want go:pkg|", got)
	}
	if got := getContainerKey("other:pkg|Type.Method"); got != "" {
		t.Errorf("getContainerKey(other:...) = %q, want empty", got)
	}

	// isTestPath: filename ending in "test" (no directory segment ending in test) is NOT a test path.
	if isTestPath("plugins/p/mytest.go") {
		t.Error("isTestPath(plugins/p/mytest.go) = true, want false")
	}
	if isTestPath("mytest") {
		t.Error("isTestPath(mytest) = true, want false")
	}

	// isWithinDir exact equality.
	if !isWithinDir("sdk", "sdk") {
		t.Error("isWithinDir(sdk, sdk) = false, want true")
	}

	// isGeneratedContract outside contracts/ is false.
	if isGeneratedContract("libs/other/foo.pb.go") {
		t.Error("isGeneratedContract(libs/other/foo.pb.go) = true, want false")
	}
	if !isGeneratedContract("libs/contracts/foo.pb.go") {
		t.Error("isGeneratedContract(libs/contracts/foo.pb.go) = false, want true")
	}

	// Container propagation through uses and edges.
	l := layout{
		root:        "/repo",
		modulePath:  "fixture/",
		connectPath: "fixture/protocol/connect",
		sdkGoPath:   "fixture/sdk",
		sdkGoDir:    "sdk",
		protocolDir: "protocol",
		sdkTSDir:    "sdk-ts",
		libraryDirs: []string{"sdk"},
	}
	part := usage{
		items: []item{
			{Key: "go:fixture/sdk/a|T", Name: "sdk/a.T", Position: "sdk/a/a.go:1"},
			{Key: "go:fixture/sdk/a|T", Name: "sdk/a.T", Position: "sdk/a/a.go:1"}, // duplicate skipped
			{Key: "go:fixture/sdk/a|U", Name: "sdk/a.U", Position: "sdk/a/a.go:2"},
			{Key: "go:fixture/sdk/a|V", Name: "sdk/a.V", Position: "sdk/a/a.go:3"},
			{Key: "rpc:Svc.Dead", Name: "Svc.Dead", Position: "libs/contracts/svc.pb.go:1"},
		},
		uses: []use{
			// Consumer calls T.Method -> keeps container T alive (g.addContainer(one.target)).
			{target: "go:fixture/sdk/a|T.Method", file: "plugins/p/main.go", user: "go:fixture/plugins/p|Main"},
			// Library method U.Helper uses V -> consumer uses U.Helper -> keeps U alive (g.addContainer(one.user)).
			{target: "go:fixture/sdk/a|V", file: "sdk/a/a.go", user: "go:fixture/sdk/a|U.Helper"},
			{target: "go:fixture/sdk/a|U.Helper", file: "plugins/p/main.go", user: "go:fixture/plugins/p|Main"},
		},
	}
	dead := findDeadExports([]usage{part}, l)
	if len(dead) != 1 || dead[0].name != "Svc.Dead" {
		t.Fatalf("findDeadExports() = %+v, want [Svc.Dead]", dead)
	}

	// Edge container propagation: g.addContainer(edge[1]) keeps container of edge[1] alive when edge[1] is consumed.
	edgePart := usage{
		items: []item{
			{Key: "go:fixture/sdk/a|Iface", Name: "sdk/a.Iface", Position: "sdk/a/a.go:1"},
		},
		uses: []use{
			{target: "go:fixture/sdk/a|Iface.Do", file: "plugins/p/main.go", user: "go:fixture/plugins/p|Main"},
		},
		edges: [][2]string{
			{"go:fixture/sdk/a|Impl.Do", "go:fixture/sdk/a|Iface.Do"},
		},
	}
	if deadEdge := findDeadExports([]usage{edgePart}, l); len(deadEdge) != 0 {
		t.Fatalf("findDeadExports(edge) = %+v, want none", deadEdge)
	}
}
