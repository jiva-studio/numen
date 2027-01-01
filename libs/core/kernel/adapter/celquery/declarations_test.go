package celquery

import (
	"errors"
	"slices"
	"testing"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/types"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

func TestCatalogDeclaresTheTypesAndOverloadNamesUsedByCEL(t *testing.T) {
	for _, test := range []struct {
		valueType searchquery.ValueType
		celType   *cel.Type
	}{
		{searchquery.TypeStringList, cel.ListType(cel.StringType)},
		{searchquery.TypeTimestamp, cel.TimestampType},
		{searchquery.TypeSearchResults, cel.BoolType},
		{searchquery.TypeDyn, cel.DynType},
		{searchquery.TypeBool, cel.BoolType},
	} {
		if got := getType(test.valueType); !test.celType.IsExactType(got) {
			t.Errorf("type %v = %v, want %v", test.valueType, got, test.celType)
		}
	}
	env, err := newEnvironment(searchquery.GetBuiltinCatalog(), 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]string{
		"words":     {"words_string"},
		"hasLinkTo": {"hasLinkTo_string", "hasLinkTo_string_string"},
	} {
		var ids []string
		for _, overload := range env.Functions()[name].OverloadDecls() {
			ids = append(ids, overload.ID())
		}
		if !slices.Equal(ids, want) {
			t.Errorf("%s overloads = %v, want %v", name, ids, want)
		}
	}
}

func TestPluginFunctionRetainsTypedArgumentsInOrder(t *testing.T) {
	catalog := searchquery.GetBuiltinCatalog()
	catalog.Functions = append(catalog.Functions, searchquery.Function{
		PluginID: "md.test.shelf", Name: "onShelf", Result: searchquery.TypeBool,
		Args:     []searchquery.ValueType{searchquery.TypeString, searchquery.TypeInt, searchquery.TypeBool},
		ArgNames: []string{"name", "rank", "isPublic"},
	})
	parser := NewParser(searchquery.DefaultLimits())
	node, err := parser.ParseQuery("onShelf(\"east\", 42, true)", catalog)
	if err != nil {
		t.Fatal(err)
	}
	want := []searchquery.Argument{
		{Name: "name", Type: searchquery.TypeString, String: "east"},
		{Name: "rank", Type: searchquery.TypeInt, Int: 42},
		{Name: "isPublic", Type: searchquery.TypeBool, Bool: true},
	}
	call := node.Leaf.Call
	if call.PluginID != "md.test.shelf" || call.Function != "onShelf" || !slices.Equal(call.Arguments, want) {
		t.Errorf("onShelf = %+v, want %+v", call, want)
	}

	_, err = parser.ParseQuery("onShelf(\"east\", size, true)", catalog)
	pe, ok := errors.AsType[*searchquery.ParseError](err)
	if !ok || len(pe.Problems) != 1 || pe.Problems[0].Message != messageArgument || pe.Problems[0].Params["function"] != "onShelf" {
		t.Errorf("onShelf with variable = %v, want a literal argument error", err)
	}
}

func TestPluginArgumentsRejectTheWrongLiteralKind(t *testing.T) {
	factory := ast.NewExprFactory()
	for _, value := range []ast.Expr{
		factory.NewLiteral(1, types.Int(3)),
		factory.NewLiteral(2, types.Bool(true)),
		factory.NewLiteral(3, types.Double(2.5)),
	} {
		if arg, ok := getArgument(value, "name", searchquery.TypeString); ok {
			t.Errorf("string argument accepted %+v", arg)
		}
	}
}

func TestFunctionConversionRejectsMissingArgumentTypesAndMemberCalls(t *testing.T) {
	factory := ast.NewExprFactory()
	key := factory.NewLiteral(1, types.String("east"))
	f := searchquery.Function{Name: "shelved", PluginID: "md.test.shelf", ArgNames: []string{"shelf"}}
	c := converter{sink: &sink{source: ast.NewSourceInfo(nil), text: newQueryText("shelved")}, catalog: searchquery.Catalog{Functions: []searchquery.Function{f}}}
	c.convertFunction(factory.NewCall(2, "shelved", key), f)
	c.convertOther(factory.NewMemberCall(3, "shelved", factory.NewIdent(4, "title"), key))
	if len(c.problems) != 2 || c.problems[0].Message != messageArgument || c.problems[1].Message != messageCondition {
		t.Errorf("invalid function calls = %+v", c.problems)
	}
}
