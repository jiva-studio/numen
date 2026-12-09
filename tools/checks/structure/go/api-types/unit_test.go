package apitypes

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestDescribeKindAndGetPluginNameAndCalleeIdent(t *testing.T) {
	if got := describeKind(shape{Kind: kindOther, Text: "chan int"}); got != "chan int" {
		t.Errorf("kindOther = %q", got)
	}
	if got := describeKind(shape{Kind: kindArray}); got != "an array" {
		t.Errorf("kindArray = %q", got)
	}
	if got := describeKind(shape{Kind: kindObject}); got != "an object" {
		t.Errorf("kindObject = %q", got)
	}
	if got := describeKind(shape{Kind: kindString}); got != "a string" {
		t.Errorf("kindString = %q", got)
	}

	l := layout{modulePath: "example.com/repo/"}
	if got := l.getPluginName("example.com/repo/plugins/sync/backend/api"); got != "sync" {
		t.Errorf("getPluginName = %q, want sync", got)
	}
	if got := l.getPluginName("example.com/other/plugins/sync"); got != "" {
		t.Errorf("getPluginName other = %q, want empty", got)
	}

	id := ast.NewIdent("Handle")
	if got := getCalleeIdent(&ast.ParenExpr{X: id}); got != id {
		t.Errorf("Ident = %v, want Handle", got)
	}
	if got := getCalleeIdent(&ast.SelectorExpr{X: ast.NewIdent("srv"), Sel: id}); got != id {
		t.Errorf("SelectorExpr = %v, want Handle", got)
	}
	if got := getCalleeIdent(&ast.IndexExpr{X: id}); got != id {
		t.Errorf("IndexExpr = %v, want Handle", got)
	}
	if got := getCalleeIdent(&ast.IndexListExpr{X: id}); got != id {
		t.Errorf("IndexListExpr = %v, want Handle", got)
	}
	if got := getCalleeIdent(&ast.BasicLit{}); got != nil {
		t.Errorf("BasicLit = %v, want nil", got)
	}
}

func TestReadJSONTag(t *testing.T) {
	name, opts, skipped := readJSONTag("")
	if name != "" || opts != nil || skipped {
		t.Fatalf("empty tag = (%q, %v, %v)", name, opts, skipped)
	}
	name, opts, skipped = readJSONTag(`json:"-"`)
	if name != "" || opts != nil || !skipped {
		t.Fatalf("skip tag = (%q, %v, %v)", name, opts, skipped)
	}
	name, opts, skipped = readJSONTag(`json:"count,omitempty,string"`)
	if name != "count" || !slices.Equal(opts, []string{"omitempty", "string"}) || skipped {
		t.Fatalf("options tag = (%q, %v, %v)", name, opts, skipped)
	}
}

func TestCompareShapesAndCompareAPIs(t *testing.T) {
	t.Run("any short-circuits comparison", func(t *testing.T) {
		var findings []string
		compareShapes(&findings, "x", shape{Kind: kindAny}, shape{Kind: kindNumber}, false)
		compareShapes(&findings, "x", shape{Kind: kindNumber}, shape{Kind: kindAny}, false)
		if len(findings) != 0 {
			t.Fatalf("findings = %v, want none", findings)
		}
	})

	t.Run("kindOther and mismatched kinds", func(t *testing.T) {
		var findings []string
		compareShapes(&findings, "a", shape{Kind: kindOther, Text: "chan int"}, shape{Kind: kindOther, Text: "unknown"}, false)
		compareShapes(&findings, "b", shape{Kind: kindString}, shape{Kind: kindNumber}, false)
		if len(findings) != 2 {
			t.Fatalf("findings = %v, want 2", findings)
		}
		if !strings.Contains(findings[0], "chan int") || !strings.Contains(findings[0], "unknown") {
			t.Errorf("findings[0] = %q", findings[0])
		}
		if !strings.Contains(findings[1], "a string") || !strings.Contains(findings[1], "a number") {
			t.Errorf("findings[1] = %q", findings[1])
		}
	})

	t.Run("string enum comparisons", func(t *testing.T) {
		var findings []string
		compareShapes(&findings, "e1", shape{Kind: kindString, Values: []string{"a", "b"}}, shape{Kind: kindString, Values: []string{"b", "c", ""}}, false)
		compareShapes(&findings, "e2", shape{Kind: kindString, Values: []string{"a"}}, shape{Kind: kindString}, false)
		compareShapes(&findings, "e3", shape{Kind: kindString}, shape{Kind: kindString, Values: []string{"z"}}, false)
		compareShapes(&findings, "e4", shape{Kind: kindString}, shape{Kind: kindString}, false)
		if len(findings) != 4 {
			t.Fatalf("findings = %v, want 4", findings)
		}
	})

	t.Run("array, record, and object field optionality", func(t *testing.T) {
		var findings []string
		elemNum := shape{Kind: kindNumber}
		elemStr := shape{Kind: kindString}
		compareShapes(&findings, "arr", shape{Kind: kindArray, Element: &elemNum}, shape{Kind: kindArray, Element: &elemStr}, false)
		compareShapes(&findings, "rec", shape{Kind: kindRecord, Element: &elemNum}, shape{Kind: kindRecord, Element: &elemStr}, false)
		compareShapes(&findings, "nilElem", shape{Kind: kindArray}, shape{Kind: kindArray}, false)

		goObj := shape{Kind: kindObject, Fields: map[string]field{
			"optGo":   {IsOptional: true, Shape: elemNum},
			"reqGo":   {IsOptional: false, Shape: elemNum},
			"onlyGo":  {IsOptional: false, Shape: elemStr},
			"matched": {IsOptional: true, Shape: elemStr},
		}}
		tsObj := shape{Kind: kindObject, Fields: map[string]field{
			"optGo":   {IsOptional: false, Shape: elemNum},
			"reqGo":   {IsOptional: true, Shape: elemNum},
			"onlyTS":  {IsOptional: false, Shape: elemStr},
			"matched": {IsOptional: true, Shape: elemStr},
		}}
		compareShapes(&findings, "resp", goObj, tsObj, false)
		var reqFindings []string
		compareShapes(&reqFindings, "req", goObj, tsObj, true)
		if len(findings) != 6 {
			t.Fatalf("resp findings = %v, want 6", findings)
		}
		if len(reqFindings) != 2 {
			t.Fatalf("req findings = %v, want 2 (optionality ignored in requests)", reqFindings)
		}
	})

	t.Run("compareAPIs covers failures, uncalled backend, missing method, and matched call", func(t *testing.T) {
		served := map[string][]servedMethod{
			"alpha": {{name: "Ping", request: shape{Kind: kindObject}, response: shape{Kind: kindString}}},
			"beta":  {{name: "Save", request: shape{Kind: kindString}, response: shape{Kind: kindNumber}}},
		}
		frontends := map[string]frontend{
			"alpha": {},
			"beta": {
				Failures: []tsFailure{{Place: "api.ts:1", Reason: "dynamic"}},
				Calls: []tsCall{
					{Method: "Missing", Place: "api.ts:2"},
					{Method: "Save", Place: "api.ts:3", Request: shape{Kind: kindString}, Response: shape{Kind: kindBoolean}},
				},
			},
		}
		findings, count := compareAPIs(served, frontends)
		if count.methods != 2 || count.calls != 2 {
			t.Fatalf("count = %+v, want {2, 2}", count)
		}
		if len(findings) != 4 {
			t.Fatalf("findings = %+v, want 4", findings)
		}
	})
}

func TestShapeBuilder_CoversAllGoTypes(t *testing.T) {
	b := shapeBuilder{}

	// Basic types including complex (kindOther).
	if got := getBasicShape(types.Typ[types.String]); got.Kind != kindString {
		t.Errorf("string = %+v", got)
	}
	if got := getBasicShape(types.Typ[types.Bool]); got.Kind != kindBoolean {
		t.Errorf("bool = %+v", got)
	}
	if got := getBasicShape(types.Typ[types.Int64]); got.Kind != kindNumber {
		t.Errorf("int64 = %+v", got)
	}
	if got := getBasicShape(types.Typ[types.Complex128]); got.Kind != kindOther {
		t.Errorf("complex128 = %+v", got)
	}

	// Slices, arrays, []byte, maps, interfaces, channels.
	if got := b.getShape(types.NewSlice(types.Typ[types.Byte]), nil); got.Kind != kindString {
		t.Errorf("[]byte = %+v, want string", got)
	}
	if got := b.getShape(types.NewArray(types.Typ[types.Int], 3), nil); got.Kind != kindArray || got.Element.Kind != kindNumber {
		t.Errorf("[3]int = %+v", got)
	}
	if got := b.getShape(types.NewMap(types.Typ[types.String], types.Typ[types.Bool]), nil); got.Kind != kindRecord || got.Element.Kind != kindBoolean {
		t.Errorf("map[string]bool = %+v", got)
	}
	if got := b.getShape(types.NewInterfaceType(nil, nil).Complete(), nil); got.Kind != kindAny {
		t.Errorf("any = %+v", got)
	}
	if got := b.getShape(types.NewChan(types.SendRecv, types.Typ[types.Int]), nil); got.Kind != kindOther {
		t.Errorf("chan int = %+v", got)
	}

	// Unbound and bound TypeParam, plus stack overflow guard (> 64).
	tp := types.NewTypeParam(types.NewTypeName(token.NoPos, nil, "T", nil), nil)
	if got := b.getShape(tp, nil); got.Kind != kindOther {
		t.Errorf("unbound TypeParam = %+v", got)
	}
	boundBuilder := shapeBuilder{bindings: map[*types.TypeParam]types.Type{tp: types.Typ[types.String]}}
	if got := boundBuilder.getShape(tp, nil); got.Kind != kindString {
		t.Errorf("bound TypeParam = %+v", got)
	}
	deepStack := make([]types.Type, 65)
	if got := boundBuilder.getShape(tp, deepStack); got.Kind != kindOther {
		t.Errorf("deep TypeParam = %+v", got)
	}

	// Named enum, MarshalJSON, MarshalText, recursive named type, nil-pkg named type.
	pkg := types.NewPackage("example.com/p", "p")
	enumName := types.NewTypeName(token.NoPos, pkg, "Status", nil)
	enumType := types.NewNamed(enumName, types.Typ[types.String], nil)
	pkg.Scope().Insert(types.NewConst(token.NoPos, pkg, "StatusOpen", enumType, constant.MakeString("open")))
	pkg.Scope().Insert(types.NewConst(token.NoPos, pkg, "StatusDone", enumType, constant.MakeString("done")))
	pkg.Scope().Insert(types.NewConst(token.NoPos, pkg, "StatusEmpty", enumType, constant.MakeString("")))
	pkg.Scope().Insert(types.NewConst(token.NoPos, pkg, "OtherConst", types.Typ[types.String], constant.MakeString("x")))
	if got := b.getShape(enumType, nil); got.Kind != kindString || !reflect.DeepEqual(got.Values, []string{"done", "open"}) {
		t.Errorf("enum = %+v", got)
	}

	nilPkgNamed := types.NewNamed(types.NewTypeName(token.NoPos, nil, "NoPkg", nil), types.Typ[types.String], nil)
	if got := listEnumValues(nilPkgNamed); got != nil {
		t.Errorf("listEnumValues(nil pkg) = %v, want nil", got)
	}

	// MarshalJSON -> kindAny, MarshalText -> kindString, recursive -> kindAny.
	jsonNamed := types.NewNamed(types.NewTypeName(token.NoPos, pkg, "CustomJSON", nil), types.NewStruct(nil, nil), nil)
	jsonNamed.AddMethod(types.NewFunc(token.NoPos, pkg, "MarshalJSON", types.NewSignatureType(types.NewVar(token.NoPos, pkg, "", jsonNamed), nil, nil, nil, nil, false)))
	if got := b.getShape(jsonNamed, nil); got.Kind != kindAny {
		t.Errorf("MarshalJSON = %+v, want any", got)
	}
	textNamed := types.NewNamed(types.NewTypeName(token.NoPos, pkg, "CustomText", nil), types.NewStruct(nil, nil), nil)
	textNamed.AddMethod(types.NewFunc(token.NoPos, pkg, "MarshalText", types.NewSignatureType(types.NewVar(token.NoPos, pkg, "", textNamed), nil, nil, nil, nil, false)))
	if got := b.getShape(textNamed, nil); got.Kind != kindString {
		t.Errorf("MarshalText = %+v, want string", got)
	}
	recNamed := types.NewNamed(types.NewTypeName(token.NoPos, pkg, "Node", nil), nil, nil)
	recStruct := types.NewStruct([]*types.Var{types.NewField(token.NoPos, pkg, "Next", types.NewPointer(recNamed), false)}, nil)
	recNamed.SetUnderlying(recStruct)
	if got := b.getShape(recNamed, nil); got.Kind != kindObject || got.Fields["Next"].Shape.Kind != kindAny || !got.Fields["Next"].IsOptional {
		t.Errorf("recursive Node = %+v", got)
	}

	// Embedded structs, field shadowing, skipped fields, unexported fields, string/omitzero options.
	embeddedStruct := types.NewStruct([]*types.Var{
		types.NewField(token.NoPos, pkg, "Shared", types.Typ[types.String], false),
		types.NewField(token.NoPos, pkg, "Shadowed", types.Typ[types.Bool], false),
	}, nil)
	embeddedNamed := types.NewNamed(types.NewTypeName(token.NoPos, pkg, "Base", nil), embeddedStruct, nil)
	outerStruct := types.NewStruct([]*types.Var{
		types.NewField(token.NoPos, pkg, "Base", types.NewPointer(embeddedNamed), true),
		types.NewField(token.NoPos, pkg, "Shadowed", types.Typ[types.Int], false),
		types.NewField(token.NoPos, pkg, "Skipped", types.Typ[types.Int], false),
		types.NewField(token.NoPos, pkg, "hidden", types.Typ[types.Int], false),
		types.NewField(token.NoPos, pkg, "NumAsStr", types.Typ[types.Int], false),
		types.NewField(token.NoPos, pkg, "BoolAsStr", types.Typ[types.Bool], false),
	}, []string{
		"",
		`json:"Shadowed,omitzero"`,
		`json:"-"`,
		"",
		`json:"num,string"`,
		`json:"flag,string"`,
	})
	gotObj := b.getShape(outerStruct, nil)
	if len(gotObj.Fields) != 4 {
		t.Fatalf("outerStruct fields = %+v, want 4", gotObj.Fields)
	}
	if gotObj.Fields["Shared"].Shape.Kind != kindString {
		t.Errorf("embedded Shared = %+v", gotObj.Fields["Shared"])
	}
	if gotObj.Fields["Shadowed"].Shape.Kind != kindNumber || !gotObj.Fields["Shadowed"].IsOptional {
		t.Errorf("Shadowed = %+v", gotObj.Fields["Shadowed"])
	}
	if gotObj.Fields["num"].Shape.Kind != kindString || gotObj.Fields["flag"].Shape.Kind != kindString {
		t.Errorf("string-encoded fields = %+v, %+v", gotObj.Fields["num"], gotObj.Fields["flag"])
	}
}
