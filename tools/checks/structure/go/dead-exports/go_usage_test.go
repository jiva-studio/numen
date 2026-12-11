package deadexports

import (
	"go/types"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func newFixtureLayout(dir string) layout {
	return layout{
		root:        dir,
		modulePath:  "fixture/",
		connectPath: "fixture/protocol/connect",
		sdkGoPath:   "fixture/sdk",
		sdkGoDir:    "sdk",
		protocolDir: "protocol",
		sdkTSDir:    "sdk-ts",
		libraryDirs: []string{"sdk", "sdk-ts"},
	}
}

func writeUsageFixture(t *testing.T) string {
	t.Helper()
	return load.WriteFiles(t, map[string]string{
		"protocol/connect/client.go": `package connect

type AStructServiceClient struct{}

type SampleServiceClient interface {
	Ping()
}

type NotAClient interface {
	Other()
}
`,
		"sdk/base/base.go": `package base

import (
	"bytes"
	"io"
)

type Runner interface {
	Run()
}

type Repeater interface {
	Run()
}

type Closer interface {
	io.Closer
}

type Service interface {
	io.Closer
	Run()
}

type Odd struct{}

func (Odd) Run(times int) {}

type BaseImpl struct{}

func (BaseImpl) Run() {}

func (BaseImpl) Close() error { return nil }

type Buffered struct {
	*bytes.Buffer
}
`,
		"sdk/extra/extra.go": `package extra

import (
	"fixture/sdk/base"
	"fixture/sdk/more"
)

var _ = more.MoreRunner{}

type ExtraRunner struct{}

func (*ExtraRunner) Run() {}

func Make() base.Runner { return &ExtraRunner{} }
`,
		"sdk/more/more.go": `package more

type MoreRunner struct{}

func (MoreRunner) Run() {}
`,
		"sdk/servertest/support.go": `package servertest

func SupportHelper() {}
`,
		"plugins/demo/main.go": `package demo

import (
	"fixture/protocol/connect"
	"fixture/sdk/base"
	"fixture/sdk/extra"
)

type Writer interface {
	Write(p []byte) (int, error)
}

type Local struct{}

func (Local) Run() {}

func Each(visitor interface{ Visit() }) { visitor.Visit() }

func UseAll(c connect.SampleServiceClient, other connect.NotAClient) {
	c.Ping()
	other.Other()
	_ = extra.Make()
	_ = base.Buffered{}
}
`,
		"plugins/demo/main_test.go": `package demo

import "fixture/sdk/servertest"

func useSupport() { servertest.SupportHelper() }
`,
		"plugins/helper/helper.go": `package helper

import "fixture/sdk/servertest"

func Help() { servertest.SupportHelper() }
`,
		"plugins/helper/helper_test.go": `package helper

func useHelp() { Help() }
`,
	})
}

func findPackage(t *testing.T, pkgs []*packages.Package, pkgPath string, isTest bool) *packages.Package {
	t.Helper()
	for _, pkg := range pkgs {
		if pkg.PkgPath == pkgPath && load.IsTestVariant(pkg) == isTest && !strings.HasSuffix(pkg.ID, ".test") {
			return pkg
		}
	}
	t.Fatalf("package %s (test variant %v) is not loaded", pkgPath, isTest)
	return nil
}

func listProduction(pkgs []*packages.Package) []*packages.Package {
	return slices.DeleteFunc(slices.Clone(pkgs), load.IsTestVariant)
}

func getInterfaceMethod(t *testing.T, pkg *packages.Package, typeName string) *types.Func {
	t.Helper()
	return getFirstMethod(t, pkg.Types.Scope().Lookup(typeName).Type())
}

func getFirstMethod(t *testing.T, typ types.Type) *types.Func {
	t.Helper()
	iface, ok := typ.Underlying().(*types.Interface)
	if !ok {
		t.Fatalf("%s is not an interface", typ)
	}
	return iface.Method(0)
}

func TestCollectGoUsage_ReadsEveryPackageAfterOneWithoutTypes(t *testing.T) {
	dir := writeUsageFixture(t)
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	untyped := &packages.Package{ID: "fixture/untyped", PkgPath: "fixture/untyped"}
	got := collectGoUsage([][]*packages.Package{append([]*packages.Package{untyped}, pkgs...)}, newFixtureLayout(dir))
	if !slices.ContainsFunc(got.items, func(one item) bool { return one.Key == "rpc:SampleService.Ping" }) {
		t.Errorf("items %+v, want rpc:SampleService.Ping among them", got.items)
	}
}

func TestCollectGoUsage_SkipsAPackageMissingTypesTypeInformationOrFileSet(t *testing.T) {
	dir := writeUsageFixture(t)
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	l := newFixtureLayout(dir)
	base := findPackage(t, pkgs, "fixture/sdk/base", false)
	withoutTypes, withoutInfo, withoutFileSet, withoutTypesAndInfo := *base, *base, *base, *base
	withoutTypes.Types = nil
	withoutInfo.TypesInfo = nil
	withoutFileSet.Fset = nil
	withoutTypesAndInfo.Types, withoutTypesAndInfo.TypesInfo = nil, nil
	for name, broken := range map[string]*packages.Package{
		"no types":                         &withoutTypes,
		"no type information":              &withoutInfo,
		"no file set":                      &withoutFileSet,
		"no types and no type information": &withoutTypesAndInfo,
	} {
		t.Run(name, func(t *testing.T) {
			got := collectGoUsage([][]*packages.Package{{broken}}, l)
			if len(got.items) != 0 || len(got.uses) != 0 || len(got.edges) != 0 {
				t.Errorf("collectGoUsage read %+v from a package with %s, want nothing", got, name)
			}
		})
	}
}

func TestCollectGoUsage_SkipsATestPackageMissingTypesTypeInformationOrFileSet(t *testing.T) {
	dir := writeUsageFixture(t)
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	l := newFixtureLayout(dir)
	demo := findPackage(t, pkgs, "fixture/plugins/demo", true)
	withoutTypes, withoutInfo, withoutFileSet := *demo, *demo, *demo
	withoutTypes.Types = nil
	withoutInfo.TypesInfo = nil
	withoutFileSet.Fset = nil
	for name, broken := range map[string]*packages.Package{
		"no types":            &withoutTypes,
		"no type information": &withoutInfo,
		"no file set":         &withoutFileSet,
	} {
		t.Run(name, func(t *testing.T) {
			got := collectGoUsage([][]*packages.Package{append(listProduction(pkgs), broken)}, l)
			if len(got.testUses) != 0 {
				t.Errorf("test uses %+v read from a test package with %s, want none", got.testUses, name)
			}
		})
	}
}

func TestCollectGoUsage_CountsOnlyTestFilesOfATestPackageAsTestUses(t *testing.T) {
	dir := writeUsageFixture(t)
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	got := collectGoUsage([][]*packages.Package{pkgs}, newFixtureLayout(dir))
	if len(got.testUses) != 1 || got.testUses[0].file != "plugins/demo/main_test.go" {
		t.Errorf("test uses %+v, want the one of plugins/demo/main_test.go", got.testUses)
	}
}

func TestCollectGoUsage_ReadsTheRPCAfterAStructNamedLikeAClient(t *testing.T) {
	dir := writeUsageFixture(t)
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	l := newFixtureLayout(dir)
	got := l.listRPCItems(findPackage(t, pkgs, "fixture/protocol/connect", false))
	if len(got) != 1 || got[0].Key != "rpc:SampleService.Ping" {
		t.Errorf("RPC items %+v, want rpc:SampleService.Ping only", got)
	}
}

func TestCollectGoUsage_ListsEachEdgeOnceBetweenNamedMethods(t *testing.T) {
	dir := writeUsageFixture(t)
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	got := collectGoUsage([][]*packages.Package{pkgs}, newFixtureLayout(dir))
	seen := map[[2]string]bool{}
	for _, edge := range got.edges {
		if edge[0] == "" || edge[1] == "" {
			t.Errorf("edge %q names no method", edge)
		}
		if seen[edge] {
			t.Errorf("edge %q is given twice", edge)
		}
		seen[edge] = true
		if strings.Contains(edge[0], "|Repeater.") || strings.Contains(edge[0], "|Runner.") || strings.Contains(edge[0], "|Odd.") {
			t.Errorf("edge %q leads from an interface", edge)
		}
	}
	for _, want := range [][2]string{
		{"go:fixture/sdk/base|BaseImpl.Run", "go:fixture/sdk/base|Runner.Run"},
		{"go:fixture/sdk/extra|ExtraRunner.Run", "go:fixture/sdk/base|Runner.Run"},
		{"go:fixture/sdk/more|MoreRunner.Run", "go:fixture/sdk/base|Runner.Run"},
		{"go:fixture/sdk/base|BaseImpl.Run", "go:fixture/sdk/base|Service.Run"},
	} {
		if !seen[want] {
			t.Errorf("edges %q, want %q among them", got.edges, want)
		}
	}
}

func TestListSDKTypes_ListsATypeOnceWhenTwoRootsReachIt(t *testing.T) {
	dir := writeUsageFixture(t)
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	l := newFixtureLayout(dir)
	extra := findPackage(t, pkgs, "fixture/sdk/extra", false)
	base := findPackage(t, pkgs, "fixture/sdk/base", false)
	got := l.listSDKTypes([]*types.Package{extra.Types, base.Types})
	var names []string
	for _, one := range got {
		names = append(names, one.Obj().Pkg().Path()+"."+one.Obj().Name())
	}
	slices.Sort(names)
	want := []string{"fixture/sdk/base.BaseImpl", "fixture/sdk/base.Buffered", "fixture/sdk/base.Odd", "fixture/sdk/extra.ExtraRunner", "fixture/sdk/more.MoreRunner"}
	if !slices.Equal(names, want) {
		t.Errorf("listSDKTypes = %v, want %v", names, want)
	}
}

func TestGetOwnInterfaceMethodKey_NamesOnlyAnInterfaceMethodOfTheConsumers(t *testing.T) {
	dir := writeUsageFixture(t)
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	l := newFixtureLayout(dir)
	demo := findPackage(t, pkgs, "fixture/plugins/demo", false)
	connect := findPackage(t, pkgs, "fixture/protocol/connect", false)
	run, _, _ := types.LookupFieldOrMethod(demo.Types.Scope().Lookup("Local").Type(), false, demo.Types, "Run")
	base := findPackage(t, pkgs, "fixture/sdk/base", false)
	var closer *types.Func
	for _, imported := range base.Types.Imports() {
		if imported.Path() == "io" {
			closer = getFirstMethod(t, imported.Scope().Lookup("Closer").Type())
		}
	}
	each, ok := demo.Types.Scope().Lookup("Each").Type().(*types.Signature)
	if !ok {
		t.Fatal("Each is not a function")
	}
	visitor := getFirstMethod(t, each.Params().At(0).Type())
	failure := getFirstMethod(t, types.Universe.Lookup("error").Type())
	for _, one := range []struct {
		name string
		fn   types.Object
		want string
	}{
		{"an interface method of the plugin", getInterfaceMethod(t, demo, "Writer"), "go:fixture/plugins/demo|Writer.Write"},
		{"an interface method of the protocol", getInterfaceMethod(t, connect, "NotAClient"), ""},
		{"a method of a struct of the plugin", run, ""},
		{"an interface method of the SDK", getInterfaceMethod(t, base, "Runner"), ""},
		{"an interface method of the standard library", closer, ""},
		{"a method of an unnamed interface", visitor, ""},
		{"the method of error", failure, ""},
	} {
		if got := l.getOwnInterfaceMethodKey(one.fn); got != one.want {
			t.Errorf("getOwnInterfaceMethodKey of %s = %q, want %q", one.name, got, one.want)
		}
	}
}

func TestClassify_PlacesNoConsumerInTheProtocol(t *testing.T) {
	l := layout{protocolDir: "libs/shared/protocol", libraryDirs: []string{"libs/plugin/sdk-go"}, sdkGoDir: "libs/plugin/sdk-go"}
	if kind, consumer := l.classify("libs/shared/protocol/gen/client.go"); kind != placeNone || consumer != "" {
		t.Errorf("classify of a protocol file = (%v, %q), want no consumer", kind, consumer)
	}
}

func TestFindDeadExports_KeepsAContainerWhoseMethodOnlyATestReachesThroughAnEdge(t *testing.T) {
	part := usage{
		items:    []item{{Key: "go:fixture/sdk/a|Frame", Name: "sdk/a.Frame", Position: "sdk/a/a.go:1"}},
		testUses: []use{{target: "go:fixture/sdk/a|Frame.Read", file: "plugins/p/main_test.go", user: ""}},
		edges:    [][2]string{{"go:fixture/sdk/a|Open", "go:fixture/sdk/a|Frame.Read"}},
	}
	if got := findDeadExports([]usage{part}, newFixtureLayout("/repo")); len(got) != 0 {
		t.Errorf("findDeadExports = %+v, want none", got)
	}
}

func TestFindDeadExports_ReportsAnItemListedTwiceOnce(t *testing.T) {
	dead := item{Key: "go:fixture/sdk/a|Orphan", Name: "sdk/a.Orphan", Position: "sdk/a/a.go:3"}
	got := findDeadExports([]usage{{items: []item{dead}}, {items: []item{dead}}}, newFixtureLayout("/repo"))
	if len(got) != 1 || got[0].name != "sdk/a.Orphan" {
		t.Errorf("findDeadExports = %+v, want sdk/a.Orphan once", got)
	}
}

func TestCollectGoUsage_RecordsUsesOnlyOfTheProtocolTheSDKAndOwnNamedInterfaces(t *testing.T) {
	dir := writeUsageFixture(t)
	got := collectGoUsage([][]*packages.Package{load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")}, newFixtureLayout(dir))
	for _, one := range got.uses {
		if !strings.HasPrefix(one.target, "rpc:") && !strings.HasPrefix(one.target, "go:fixture/") || strings.Contains(one.target, "|.") {
			t.Errorf("use of %q in %s, want only the protocol, the SDK and named interfaces of the module", one.target, one.file)
		}
	}
}

func TestIsSupportKey_RefusesAKeyThatIsNotAGoKey(t *testing.T) {
	l := newFixtureLayout("/repo")
	if l.isSupportKey("fixture/sdk/servertest|SupportHelper") {
		t.Error("isSupportKey of a key without the go: prefix = true, want false")
	}
	if !l.isSupportKey("go:fixture/sdk/servertest|SupportHelper") {
		t.Error("isSupportKey of a Go key of test support = false, want true")
	}
}

func TestFindDeadExports_KeepsTheContainerOfALibraryMethodThatATestUses(t *testing.T) {
	part := usage{
		items:    []item{{Key: "go:fixture/sdk/a|Shelf", Name: "sdk/a.Shelf", Position: "sdk/a/a.go:1"}},
		uses:     []use{{target: "go:fixture/sdk/a|Label", file: "sdk/a/a.go", user: "go:fixture/sdk/a|Shelf.Sort"}},
		testUses: []use{{target: "go:fixture/sdk/a|Shelf.Sort", file: "plugins/p/main_test.go", user: ""}},
	}
	if got := findDeadExports([]usage{part}, newFixtureLayout("/repo")); len(got) != 0 {
		t.Errorf("findDeadExports = %+v, want none", got)
	}
}
