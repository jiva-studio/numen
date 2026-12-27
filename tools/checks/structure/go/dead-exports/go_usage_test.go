package deadexports

import (
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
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

type hiddenServiceClient interface {
	Secret()
}

var Default SampleServiceClient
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

type Alias = BaseImpl

type Generic[T any] struct{}

func (Generic[T]) Run() {}

var Limit = 3

const Size = 2

func reset() {}

func Walk(visitor interface{ Visit() }) { visitor.Visit() }
`,
		"sdk/extra/extra.go": `package extra

import (
	"fixture/sdk/base"
	"fixture/sdk/more"
)

var _ = more.MoreRunner{}

type ExtraRunner struct{}

func (*ExtraRunner) Run() {}

var _, Ready = 1, Make()

type Wrap struct {
	Runner base.Runner
}

func Make() base.Runner {
	runner := &ExtraRunner{}
	return runner
}
`,
		"sdk/internal/priv/priv.go": `package priv

func Hidden() {}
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

type Player interface {
	Run()
}

type Local struct{}

func (Local) Run() {}

func Start(player Player) {
	player.Run()
	base.BaseImpl{}.Run()
}

func Each(visitor interface{ Visit() }) { visitor.Visit() }

func UseAll(c connect.SampleServiceClient, other connect.NotAClient) {
	c.Ping()
	other.Other()
	_ = extra.Make()
	_ = base.Buffered{}
	_ = base.Limit + base.Size
	connect.Default.Ping()
}
`,
		"plugins/demo/main_test.go": `package demo

import "fixture/sdk/servertest"

func useSupport() {
	servertest.SupportHelper()
	servertest.SupportHelper()
}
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

func listUses(uses []use) []string {
	var found []string
	for _, one := range uses {
		found = append(found, one.target+" in "+one.file+" by "+one.user)
	}
	slices.Sort(found)
	return found
}

func compareLists(t *testing.T, name string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The items are the RPCs of the exported clients and the exported functions and types of the SDK outside internal. A use
// names an RPC, a declaration of the SDK or a method of a named interface of a consumer, and the declaration that holds
// it. An edge leads from a method of a type of the SDK to the interface method it answers. A package without types hides
// none of the packages after it, and a package read twice adds nothing.
func TestCollectGoUsage_ListsTheItemsTheUsesAndTheEdgesOnce(t *testing.T) {
	dir := writeUsageFixture(t)
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	untyped := &packages.Package{ID: "fixture/untyped", PkgPath: "fixture/untyped"}
	untypedTest := &packages.Package{ID: "fixture/untyped [fixture/untyped.test]", PkgPath: "fixture/untyped"}
	sdk := slices.DeleteFunc(slices.Clone(pkgs), func(pkg *packages.Package) bool { return !strings.HasPrefix(pkg.PkgPath, "fixture/sdk/") })
	got := collectGoUsage([][]*packages.Package{append([]*packages.Package{untyped, untypedTest}, pkgs...), sdk}, newFixtureLayout(getRealDir(t, dir)))
	var items, edges []string
	for _, one := range got.items {
		items = append(items, one.Key+" "+one.Name+" "+one.Position)
	}
	for _, one := range got.edges {
		edges = append(edges, one[0]+" answers "+one[1])
	}
	slices.Sort(items)
	slices.Sort(edges)
	compareLists(t, "items", items, []string{
		"go:fixture/sdk/base|Alias sdk/base.Alias sdk/base/base.go:39",
		"go:fixture/sdk/base|BaseImpl sdk/base.BaseImpl sdk/base/base.go:29",
		"go:fixture/sdk/base|Buffered sdk/base.Buffered sdk/base/base.go:35",
		"go:fixture/sdk/base|Closer sdk/base.Closer sdk/base/base.go:16",
		"go:fixture/sdk/base|Generic sdk/base.Generic sdk/base/base.go:41",
		"go:fixture/sdk/base|Odd sdk/base.Odd sdk/base/base.go:25",
		"go:fixture/sdk/base|Repeater sdk/base.Repeater sdk/base/base.go:12",
		"go:fixture/sdk/base|Runner sdk/base.Runner sdk/base/base.go:8",
		"go:fixture/sdk/base|Service sdk/base.Service sdk/base/base.go:20",
		"go:fixture/sdk/base|Walk sdk/base.Walk sdk/base/base.go:51",
		"go:fixture/sdk/extra|ExtraRunner sdk/extra.ExtraRunner sdk/extra/extra.go:10",
		"go:fixture/sdk/extra|Make sdk/extra.Make sdk/extra/extra.go:20",
		"go:fixture/sdk/extra|Wrap sdk/extra.Wrap sdk/extra/extra.go:16",
		"go:fixture/sdk/more|MoreRunner sdk/more.MoreRunner sdk/more/more.go:3",
		"go:fixture/sdk/servertest|SupportHelper sdk/servertest.SupportHelper sdk/servertest/support.go:3",
		"rpc:SampleService.Ping SampleService.Ping protocol/connect/client.go:6",
	})
	compareLists(t, "uses", listUses(got.uses), []string{
		"go:fixture/plugins/demo|Player.Run in plugins/demo/main.go by go:fixture/plugins/demo|Start",
		"go:fixture/sdk/base|BaseImpl in plugins/demo/main.go by go:fixture/plugins/demo|Start",
		"go:fixture/sdk/base|BaseImpl in sdk/base/base.go by go:fixture/sdk/base|Alias",
		"go:fixture/sdk/base|BaseImpl in sdk/base/base.go by go:fixture/sdk/base|BaseImpl.Close",
		"go:fixture/sdk/base|BaseImpl in sdk/base/base.go by go:fixture/sdk/base|BaseImpl.Run",
		"go:fixture/sdk/base|BaseImpl.Run in plugins/demo/main.go by go:fixture/plugins/demo|Start",
		"go:fixture/sdk/base|Buffered in plugins/demo/main.go by go:fixture/plugins/demo|UseAll",
		"go:fixture/sdk/base|Generic in sdk/base/base.go by go:fixture/sdk/base|Generic.Run",
		"go:fixture/sdk/base|Limit in plugins/demo/main.go by go:fixture/plugins/demo|UseAll",
		"go:fixture/sdk/base|Odd in sdk/base/base.go by go:fixture/sdk/base|Odd.Run",
		"go:fixture/sdk/base|Runner in sdk/extra/extra.go by go:fixture/sdk/extra|Make",
		"go:fixture/sdk/base|Runner in sdk/extra/extra.go by go:fixture/sdk/extra|Wrap",
		"go:fixture/sdk/base|Size in plugins/demo/main.go by go:fixture/plugins/demo|UseAll",
		"go:fixture/sdk/extra|ExtraRunner in sdk/extra/extra.go by go:fixture/sdk/extra|ExtraRunner.Run",
		"go:fixture/sdk/extra|ExtraRunner in sdk/extra/extra.go by go:fixture/sdk/extra|Make",
		"go:fixture/sdk/extra|Make in plugins/demo/main.go by go:fixture/plugins/demo|UseAll",
		"go:fixture/sdk/extra|Make in sdk/extra/extra.go by go:fixture/sdk/extra|Ready",
		"go:fixture/sdk/more|MoreRunner in sdk/extra/extra.go by ",
		"go:fixture/sdk/more|MoreRunner in sdk/more/more.go by go:fixture/sdk/more|MoreRunner.Run",
		"go:fixture/sdk/servertest|SupportHelper in plugins/helper/helper.go by go:fixture/plugins/helper|Help",
		"rpc:SampleService.Ping in plugins/demo/main.go by go:fixture/plugins/demo|UseAll",
	})
	compareLists(t, "test uses", listUses(got.testUses), []string{
		"go:fixture/sdk/servertest|SupportHelper in plugins/demo/main_test.go by go:fixture/plugins/demo|useSupport",
	})
	compareLists(t, "edges", edges, []string{
		"go:fixture/sdk/base|BaseImpl.Run answers go:fixture/plugins/demo|Player.Run",
		"go:fixture/sdk/base|BaseImpl.Run answers go:fixture/sdk/base|Repeater.Run",
		"go:fixture/sdk/base|BaseImpl.Run answers go:fixture/sdk/base|Runner.Run",
		"go:fixture/sdk/base|BaseImpl.Run answers go:fixture/sdk/base|Service.Run",
		"go:fixture/sdk/extra|ExtraRunner.Run answers go:fixture/plugins/demo|Player.Run",
		"go:fixture/sdk/extra|ExtraRunner.Run answers go:fixture/sdk/base|Repeater.Run",
		"go:fixture/sdk/extra|ExtraRunner.Run answers go:fixture/sdk/base|Runner.Run",
		"go:fixture/sdk/more|MoreRunner.Run answers go:fixture/plugins/demo|Player.Run",
		"go:fixture/sdk/more|MoreRunner.Run answers go:fixture/sdk/base|Repeater.Run",
		"go:fixture/sdk/more|MoreRunner.Run answers go:fixture/sdk/base|Runner.Run",
	})
}

func TestGetRelative_FollowsALinkToTheRoot(t *testing.T) {
	dir := writeUsageFixture(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	l := newFixtureLayout(getRealDir(t, dir))
	if got := l.getRelative(filepath.Join(link, "sdk", "base", "base.go")); got != "sdk/base/base.go" {
		t.Errorf("getRelative of a file behind a link = %q, want sdk/base/base.go", got)
	}
	if got := l.getRelative("sdk/base.go"); got != "" {
		t.Errorf("getRelative of a relative path = %q, want none", got)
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
	want := []string{"fixture/sdk/base.BaseImpl", "fixture/sdk/base.Buffered", "fixture/sdk/base.Odd", "fixture/sdk/extra.ExtraRunner", "fixture/sdk/extra.Wrap", "fixture/sdk/more.MoreRunner"}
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

func TestGetGoDeclKey_ReturnsNoKeyForAMethodOfAnUnnamedType(t *testing.T) {
	receiver := types.NewVar(token.NoPos, nil, "", types.NewStruct(nil, nil))
	name := ast.NewIdent("Run")
	method := types.NewFunc(token.NoPos, nil, name.Name, types.NewSignatureType(receiver, nil, nil, nil, nil, false))
	pkg := &packages.Package{PkgPath: "fixture/sdk", TypesInfo: &types.Info{Defs: map[*ast.Ident]types.Object{name: method}}}
	if got := getGoDeclKey(pkg, name); got != "" {
		t.Errorf("getGoDeclKey = %q, want no key", got)
	}
}
