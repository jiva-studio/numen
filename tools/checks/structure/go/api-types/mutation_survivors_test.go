package apitypes

import (
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func TestAPITypesDepthLimitAndMethodResolution(t *testing.T) {
	if maxDepth != 6 {
		t.Fatalf("maxDepth = %d, want 6", maxDepth)
	}

	dir := load.WriteFiles(t, map[string]string{
		"sdk/server/server.go": `package server

func Handle[Req any, Res any](mux any, method string, fn func(Req) Res) {}
func Stream[Req any, Res any](mux any, method string, fn func(Req) Res) {}
func Other[Req any, Res any](mux any, method string, fn func(Req) Res)  {}
`,
		"plugins/demo/backend/handlers.go": `package backend

import "fixture/sdk/server"

type Req struct {
	Name string ` + "`json:\"name\"`" + `
}

type Res struct {
	OK bool ` + "`json:\"ok\"`" + `
}

// 5 hops: within maxDepth (6).
func hop5[A any, B any](mux any, name string, fn func(A) B) { server.Handle[A, B](mux, name, fn) }
func hop4[A any, B any](mux any, name string, fn func(A) B) { hop5[A, B](mux, name, fn) }
func hop3[A any, B any](mux any, name string, fn func(A) B) { hop4[A, B](mux, name, fn) }
func hop2[A any, B any](mux any, name string, fn func(A) B) { hop3[A, B](mux, name, fn) }
func hop1[A any, B any](mux any, name string, fn func(A) B) { hop2[A, B](mux, name, fn) }

// 6 hops: hits depth >= maxDepth.
func deep6(mux any, name string) { server.Handle[Req, Res](mux, name, nil) }
func deep5(mux any, name string) { deep6(mux, name) }
func deep4(mux any, name string) { deep5(mux, name) }
func deep3(mux any, name string) { deep4(mux, name) }
func deep2(mux any, name string) { deep3(mux, name) }
func deep1(mux any, name string) { deep2(mux, name) }
func deep0(mux any, name string) { deep1(mux, name) }

// Non-constant method name.
func dynamicName() string { return "dyn" }

func Register(mux any) {
	hop1[Req, Res](mux, "five.hops", nil)
	deep0(mux, "too.deep")
	server.Stream[Req, Res](mux, "stream.ok", nil)
	server.Other[Req, Res](mux, "ignored.other", nil)
	server.Handle[Req, Res](mux, dynamicName(), nil)
	local := "not.const"
	server.Handle[Req, Res](mux, local, nil)
}
`,
		"outside/nonplugin.go": `package outside

import "fixture/sdk/server"

func Register(mux any) {
	server.Handle[int, int](mux, "outside.call", nil)
}
`,
	})

	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	l := layout{
		root:       dir,
		modulePath: "fixture/",
		serverPath: "fixture/sdk/server",
	}

	if got := l.getPluginName("fixture/outside/pkg"); got != "" {
		t.Fatalf("getPluginName(outside) = %q, want empty", got)
	}
	if got := l.getPluginName("fixture/plugins/demo/backend"); got != "demo" {
		t.Fatalf("getPluginName(demo) = %q, want demo", got)
	}

	served, findings := listServedMethods(pkgs, l)
	methods := served["demo"]
	var names []string
	for _, m := range methods {
		names = append(names, m.name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"five.hops", "stream.ok"}) {
		t.Fatalf("served demo methods = %v, want [five.hops stream.ok]", names)
	}
	// Verify five.hops resolved its generic Req/Res shapes through 5 hops.
	for _, m := range methods {
		if m.name == "five.hops" {
			if m.request.Kind != kindObject || m.response.Kind != kindObject {
				t.Fatalf("five.hops shapes = req:%+v res:%+v, want objects", m.request, m.response)
			}
		}
	}

	// Expect 3 unnamed findings: too.deep (too many functions), dynamicName(), local.
	if len(findings) != 3 {
		t.Fatalf("unnamed findings = %+v (len %d), want 3", findings, len(findings))
	}
	hasTooMany := false
	hasNotConst := false
	for _, f := range findings {
		if strings.Contains(f.text, "too many functions") {
			hasTooMany = true
		}
		if strings.Contains(f.text, "not a constant string") {
			hasNotConst = true
		}
		if f.place == "" || !strings.Contains(f.place, ":") {
			t.Errorf("finding place = %q, want file:line", f.place)
		}
	}
	if !hasTooMany || !hasNotConst {
		t.Fatalf("findings = %+v, want both too-many-functions and not-a-constant-string", findings)
	}
}

func TestAPITypesCompareShapesAndAPIs(t *testing.T) {
	// Any on either side yields no findings.
	var diffs []string
	compareShapes(&diffs, "x", shape{Kind: kindAny}, shape{Kind: kindString}, false)
	compareShapes(&diffs, "x", shape{Kind: kindString}, shape{Kind: kindAny}, false)
	if len(diffs) != 0 {
		t.Fatalf("kindAny diffs = %v, want none", diffs)
	}

	// kindOther on either side yields a finding even when both are kindOther.
	diffs = nil
	compareShapes(&diffs, "x", shape{Kind: kindOther, Text: "chan int"}, shape{Kind: kindOther, Text: "unknown"}, false)
	if len(diffs) != 1 {
		t.Fatalf("kindOther diffs = %v, want 1", diffs)
	}

	// Array element mismatch is detected; nil Element does not panic.
	diffs = nil
	elemStr := shape{Kind: kindString}
	elemNum := shape{Kind: kindNumber}
	compareShapes(&diffs, "list", shape{Kind: kindArray, Element: &elemStr}, shape{Kind: kindArray, Element: &elemNum}, false)
	if len(diffs) != 1 || !strings.Contains(diffs[0], "list[]") {
		t.Fatalf("array element diffs = %v, want 1 for list[]", diffs)
	}
	diffs = nil
	compareShapes(&diffs, "list", shape{Kind: kindArray, Element: nil}, shape{Kind: kindArray, Element: &elemNum}, false)
	compareShapes(&diffs, "list", shape{Kind: kindArray, Element: &elemStr}, shape{Kind: kindArray, Element: nil}, false)
	if len(diffs) != 0 {
		t.Fatalf("nil element diffs = %v, want 0", diffs)
	}

	// String enums: both sides (unsorted TS values), Go-only enum, TS-only enum.
	diffs = nil
	compareStrings(&diffs, "s", shape{Kind: kindString, Values: []string{"a", "b"}}, shape{Kind: kindString, Values: []string{"b", "a", ""}})
	if len(diffs) != 0 {
		t.Fatalf("matching enum diffs = %v, want 0", diffs)
	}
	diffs = nil
	compareStrings(&diffs, "s", shape{Kind: kindString, Values: []string{"a"}}, shape{Kind: kindString})
	if len(diffs) != 1 || !strings.Contains(diffs[0], "Go has an enumeration") {
		t.Fatalf("Go-only enum diffs = %v", diffs)
	}
	diffs = nil
	compareStrings(&diffs, "s", shape{Kind: kindString}, shape{Kind: kindString, Values: []string{"z", "a"}})
	if len(diffs) != 1 || !strings.Contains(diffs[0], "TypeScript has an enumeration (a, z)") {
		t.Fatalf("TS-only enum diffs = %v", diffs)
	}

	// Optionality mismatch in response (both directions) vs allowed in request.
	goFields := map[string]field{
		"optInGo": {IsOptional: true, Shape: shape{Kind: kindString}},
		"optInTS": {IsOptional: false, Shape: shape{Kind: kindString}},
	}
	tsFields := map[string]field{
		"optInGo": {IsOptional: false, Shape: shape{Kind: kindString}},
		"optInTS": {IsOptional: true, Shape: shape{Kind: kindString}},
	}
	diffs = nil
	compareFields(&diffs, "res", goFields, tsFields, false)
	if len(diffs) != 2 {
		t.Fatalf("response optionality diffs = %v, want 2", diffs)
	}
	diffs = nil
	compareFields(&diffs, "req", goFields, tsFields, true)
	if len(diffs) != 0 {
		t.Fatalf("request optionality diffs = %v, want 0", diffs)
	}

	// compareCall checks BOTH request and response shapes.
	served := map[string][]servedMethod{
		"demo": {
			{name: "m", request: shape{Kind: kindString}, response: shape{Kind: kindBoolean}},
		},
		"failing": {
			{name: "m", request: shape{Kind: kindString}, response: shape{Kind: kindBoolean}},
		},
		"empty": {
			{name: "m", request: shape{Kind: kindString}, response: shape{Kind: kindBoolean}},
		},
	}
	frontends := map[string]frontend{
		"demo": {
			Calls: []tsCall{{Method: "m", Place: "a.ts:1", Request: shape{Kind: kindNumber}, Response: shape{Kind: kindBoolean}}},
		},
		"failing": {
			Failures: []tsFailure{{Place: "b.ts:2", Reason: "dynamic"}},
		},
		"empty": {},
	}
	apiFindings, count := compareAPIs(served, frontends)
	if count.methods != 3 || count.calls != 1 {
		t.Fatalf("count = %+v, want {3 1}", count)
	}
	// Expect 1 request mismatch for demo, 1 failure for failing (NO "calls none"), 1 "calls none" for empty.
	if len(apiFindings) != 3 {
		t.Fatalf("apiFindings = %+v (len %d), want 3", apiFindings, len(apiFindings))
	}
}

func TestShapeBuilderMutationSurvivors(t *testing.T) {
	// listEnumValues with nil pkg returns nil.
	nilPkgNamed := types.NewNamed(types.NewTypeName(token.NoPos, nil, "NoPkg", nil), types.Typ[types.String], nil)
	if got := listEnumValues(nilPkgNamed); got != nil {
		t.Fatalf("listEnumValues(nil pkg) = %v, want nil", got)
	}

	// listEnumValues sorts values and skips non-string constants.
	pkg := types.NewPackage("fixture/e", "e")
	enumType := types.NewNamed(types.NewTypeName(token.NoPos, pkg, "Status", nil), types.Typ[types.String], nil)
	pkg.Scope().Insert(types.NewConst(token.NoPos, pkg, "Z", enumType, constant.MakeString("zeta")))
	pkg.Scope().Insert(types.NewConst(token.NoPos, pkg, "A", enumType, constant.MakeString("alpha")))
	pkg.Scope().Insert(types.NewConst(token.NoPos, pkg, "N", types.Typ[types.Int], constant.MakeInt64(1)))
	gotEnum := listEnumValues(enumType)
	if !slices.Equal(gotEnum, []string{"alpha", "zeta"}) {
		t.Fatalf("listEnumValues = %v, want [alpha zeta]", gotEnum)
	}

	// getBasicShape: complex -> kindOther, int -> kindNumber, bool -> kindBoolean.
	if s := getBasicShape(types.Typ[types.Complex64]); s.Kind != kindOther {
		t.Fatalf("complex64 kind = %q, want other", s.Kind)
	}
	if s := getBasicShape(types.Typ[types.Int]); s.Kind != kindNumber {
		t.Fatalf("int kind = %q, want number", s.Kind)
	}

	// TypeParam stack depth boundary: 64 allowed, 65 returns kindOther.
	tp := types.NewTypeParam(types.NewTypeName(token.NoPos, pkg, "T", nil), nil)
	b := shapeBuilder{bindings: map[*types.TypeParam]types.Type{tp: types.Typ[types.String]}}
	if s := b.getShape(tp, make([]types.Type, 64)); s.Kind != kindString {
		t.Fatalf("stack 64 kind = %q, want string", s.Kind)
	}
	if s := b.getShape(tp, make([]types.Type, 65)); s.Kind != kindOther {
		t.Fatalf("stack 65 kind = %q, want other", s.Kind)
	}

	// readJSONTag: no tag vs "-".
	if name, opts, skip := readJSONTag(`yaml:"x"`); name != "" || opts != nil || skip {
		t.Fatalf("readJSONTag(no json) = %q, %v, %v", name, opts, skip)
	}
	if _, _, skip := readJSONTag(`json:"-"`); !skip {
		t.Fatal("readJSONTag(json:\"-\") skip = false, want true")
	}

	// Embedded struct with explicit json tag is NOT flattened; pointer embedded without tag IS flattened.
	inner := types.NewStruct([]*types.Var{
		types.NewField(token.NoPos, pkg, "Inner", types.Typ[types.String], false),
	}, []string{`json:"inner"`})
	innerNamed := types.NewNamed(types.NewTypeName(token.NoPos, pkg, "Inner", nil), inner, nil)
	outer := types.NewStruct([]*types.Var{
		types.NewField(token.NoPos, pkg, "Inner", types.NewPointer(innerNamed), true),
		types.NewField(token.NoPos, pkg, "Named", innerNamed, true),
		types.NewField(token.NoPos, pkg, "Plain", innerNamed, false),
		types.NewField(token.NoPos, pkg, "Count", types.Typ[types.Int], false),
	}, []string{"", `json:"named"`, "", `json:"count,string"`})

	fields := (shapeBuilder{}).getFields(outer, nil)
	if _, ok := fields["inner"]; !ok {
		t.Errorf("flattened pointer embedded field missing: %+v", fields)
	}
	if _, ok := fields["named"]; !ok {
		t.Errorf("tagged embedded field missing: %+v", fields)
	}
	if _, ok := fields["Plain"]; !ok {
		t.Errorf("non-embedded untagged field missing: %+v", fields)
	}
	if fields["count"].Shape.Kind != kindString {
		t.Errorf("int with ,string tag kind = %q, want string", fields["count"].Shape.Kind)
	}
}
