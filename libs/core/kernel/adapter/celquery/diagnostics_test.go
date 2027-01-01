package celquery

import (
	"errors"
	"maps"
	"testing"

	"cel.dev/cel-go/common"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

func TestArgumentDiagnosticsDescribeTheDeclaredSignature(t *testing.T) {
	for _, test := range []struct {
		args, optional     []searchquery.ValueType
		message, arguments string
	}{
		{nil, nil, messageNoArgs, ""},
		{[]searchquery.ValueType{searchquery.TypeString}, nil, messageText, ""},
		{[]searchquery.ValueType{searchquery.TypeInt}, nil, messageNumber, ""},
		{[]searchquery.ValueType{searchquery.TypeStringList}, nil, messageTextList, ""},
		{[]searchquery.ValueType{searchquery.TypeBool}, nil, messageOneCondition, ""},
		{[]searchquery.ValueType{searchquery.TypeSearchResults}, nil, messageOneCondition, ""},
		{[]searchquery.ValueType{searchquery.TypeDyn}, nil, messageValue, ""},
		{[]searchquery.ValueType{searchquery.TypeTimestamp}, nil, messageValue, ""},
		{[]searchquery.ValueType{searchquery.TypeString}, []searchquery.ValueType{searchquery.TypeString}, messageTextAndOptional, ""},
		{[]searchquery.ValueType{searchquery.TypeString}, []searchquery.ValueType{searchquery.TypeInt}, messageArguments, "string, int"},
		{[]searchquery.ValueType{searchquery.TypeInt, searchquery.TypeString}, []searchquery.ValueType{searchquery.TypeBool}, messageArguments, "int, string, bool"},
	} {
		f := searchquery.Function{Name: "filter", Args: test.args, OptionalArgs: test.optional}
		message, params := getArgumentsMessage(f)
		want := map[string]string{"function": f.Name}
		if test.arguments != "" {
			want["arguments"] = test.arguments
		}
		if message != test.message || !maps.Equal(params, want) {
			t.Errorf("signature %+v = %s %+v, want %s %+v", f, message, params, test.message, want)
		}
	}
}

func TestCheckerNamesTheUndeclaredIdentifierOrOperator(t *testing.T) {
	for _, test := range []struct {
		name, message, param, value string
	}{
		{"shelf", messageUnknownName, paramName, "shelf"},
		{operators.LogicalAnd, messageOperator, paramOperator, "&&"},
	} {
		message, params := getCheckMessage("undeclared reference to '"+test.name+"'", searchquery.GetBuiltinCatalog())
		if message != test.message || !maps.Equal(params, map[string]string{test.param: test.value}) {
			t.Errorf("%s = %s %+v", test.name, message, params)
		}
	}
}

func TestNameWalkReportsUnknownNamesInOrder(t *testing.T) {
	for _, test := range []struct {
		text  string
		names []string
	}{
		{"title in [first, second]", []string{"first", "second"}},
		{"ghost.field", []string{"ghost"}},
		{"meaning", []string{"meaning"}},
		{"top(1)", []string{"top"}},
		{"ghost.startsWith(missing)", []string{"ghost", "missing"}},
		{"ghost.method(missing)", []string{"ghost", "method"}},
		{"ghost().stage(missing)", []string{"ghost", "stage"}},
	} {
		problems := mustParseProblems(t, test.text)
		if len(problems) != len(test.names) {
			t.Errorf("%s = %+v, want %v", test.text, problems, test.names)
			continue
		}
		for i, name := range test.names {
			if problems[i].Params[paramName] != name {
				t.Errorf("%s = %+v, want %v", test.text, problems, test.names)
			}
		}
	}
}

func TestQuotedRangesUseRuneOffsetsOnLaterLines(t *testing.T) {
	text := newQueryText("ёж\nabc")
	quoted := []span{{start: 4, end: 4}}
	for column := 1; column <= 3; column++ {
		position := searchquery.Position{Line: 2, Column: column}
		if got := isInsideAny(text, quoted, position); got != (column == 2) {
			t.Errorf("isInsideAny(%+v) = %v", position, got)
		}
	}
}

func TestExpressionPositionsOnlyRewindFunctionNames(t *testing.T) {
	factory := ast.NewExprFactory()
	text := newQueryText("words(\"x\")")
	source := ast.NewSourceInfo(common.NewTextSource("words(\"x\")"))
	for _, test := range []struct {
		expr   ast.Expr
		column int
	}{
		{factory.NewCall(1, "words"), 1},
		{factory.NewCall(2, operators.LogicalAnd), 6},
		{factory.NewIdent(3, "title"), 6},
	} {
		source.SetOffsetRange(test.expr.ID(), ast.OffsetRange{Start: 5, Stop: 6})
		if got := getExprPosition(text, source, test.expr); got.Column != test.column || got.Line != 1 {
			t.Errorf("position of expression %d = %+v, want 1:%d", test.expr.ID(), got, test.column)
		}
	}
}

func TestInvalidCatalogReportsTheDeclarationError(t *testing.T) {
	catalog := searchquery.GetBuiltinCatalog()
	catalog.Functions = append(catalog.Functions, searchquery.Function{
		Name: "words", Args: []searchquery.ValueType{searchquery.TypeString}, Result: searchquery.TypeInt,
	})
	_, err := NewParser(searchquery.DefaultLimits()).ParseQuery("words(\"x\")", catalog)
	if err == nil || errors.Unwrap(err) == nil {
		t.Errorf("conflicting declarations returned %v, want a wrapped error", err)
	}
}

func TestInvalidRecoveryLimitReportsAnUnreadableQuery(t *testing.T) {
	parser := Parser{maxDepth: -2}
	err := parser.newSyntaxError(newQueryText("("), searchquery.GetBuiltinCatalog())
	if err == nil || len(err.Problems) != 1 || err.Problems[0].Position != searchquery.StartPosition() || err.Problems[0].Message != messageUnreadable {
		t.Errorf("recovery with invalid depth = %+v", err)
	}
}
