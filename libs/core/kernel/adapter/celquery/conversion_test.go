package celquery

import (
	"slices"
	"testing"

	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/types"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

func TestSizeComparisonsPreserveTheBoundWhenTheLiteralComesFirst(t *testing.T) {
	for query, want := range map[string]searchquery.Comparison{
		"10 <= size": searchquery.ComparisonGreaterOrEqual,
		"10 > size":  searchquery.ComparisonLess,
		"10 >= size": searchquery.ComparisonLessOrEqual,
		"size < 10":  searchquery.ComparisonLess,
		"size <= 10": searchquery.ComparisonLessOrEqual,
		"size >= 10": searchquery.ComparisonGreaterOrEqual,
	} {
		node, err := parseRawQuery(query)
		if err != nil {
			t.Fatal(err)
		}
		leaf := node.Leaf
		if leaf.Attribute != searchquery.AttributeSize || leaf.Comparison != want ||
			!slices.Equal(leaf.Operands, []searchquery.Value{{Kind: searchquery.ValueInt, Int: 10}}) {
			t.Errorf("%s = %+v, want size %v 10", query, leaf, want)
		}
	}
}

func TestPropertyMembershipPreservesTheDirectionAndValues(t *testing.T) {
	for _, test := range []struct {
		query      string
		comparison searchquery.Comparison
		operands   []searchquery.Value
	}{
		{"property(\"rank\") in [1, 3]", searchquery.ComparisonIn, []searchquery.Value{
			{Kind: searchquery.ValueInt, Int: 1}, {Kind: searchquery.ValueInt, Int: 3},
		}},
		{"\"red\" in property(\"rank\")", searchquery.ComparisonContains, []searchquery.Value{
			{Kind: searchquery.ValueString, Text: "red"},
		}},
	} {
		node, err := parseRawQuery(test.query)
		if err != nil {
			t.Fatal(err)
		}
		leaf := node.Leaf
		if leaf.Kind != searchquery.LeafSet || leaf.Key != "rank" || leaf.Comparison != test.comparison || !slices.Equal(leaf.Operands, test.operands) {
			t.Errorf("%s = %+v, want property rank %v %+v", test.query, leaf, test.comparison, test.operands)
		}
	}
}

func TestDateOperandPointsToTheLiteral(t *testing.T) {
	node, err := parseRawQuery("modified >= date(\"2026-01-01\")")
	if err != nil {
		t.Fatal(err)
	}
	want := searchquery.Value{Kind: searchquery.ValueDate, Text: "2026-01-01", Position: searchquery.Position{Line: 1, Column: 18}}
	if !slices.Equal(node.Leaf.Operands, []searchquery.Value{want}) {
		t.Errorf("operands = %+v, want %+v", node.Leaf.Operands, want)
	}
}

func TestInvalidConditionsReportTheirSpecificUse(t *testing.T) {
	for query, want := range map[string]string{
		"size":                 messageSize,
		"modified":             messageModified,
		"true":                 messageCondition,
		"date(\"2026-01-01\")": messageCondition,
		"date(\"2026-01-01\") == date(\"2026-01-02\")": messageCondition,
		"property(\"rank\") == size":                   messageProperty,
		"property(\"rank\") == 1u":                     messageProperty,
		"property(\"rank\") in [size]":                 messageProperty,
		"property(\"rank\").contains(\"x\")":           messageProperty,
		"size == property(\"rank\")":                   messageSize,
		"kind == property(\"rank\")":                   messageKind,
		"hasLinkTo(\"x\", title)":                      messageLiteral,
		"words(title)":                                 messageLiteral,
		"words(\"x\").top(size)":                       messageStageLiteral,
		"words(\"x\").top(true)":                       messageStageLiteral,
	} {
		problems := mustParseProblems(t, query)
		if len(problems) != 1 || problems[0].Message != want {
			t.Errorf("%s = %+v, want %s", query, problems, want)
		}
	}
}

func TestOnlyGlobalCallsMatchAQueryFunction(t *testing.T) {
	factory := ast.NewExprFactory()
	title := factory.NewIdent(1, "title")
	key := factory.NewLiteral(2, types.String("rank"))
	member := factory.NewMemberCall(3, "property", title, key)
	if isCallOf(member, "property") || isCallOf(title, "property") || isCallOf(factory.NewCall(4, "date", key), "property") {
		t.Error("a member, variable or unrelated function matched property")
	}
	if isIdent(key, "title") || isIdent(title, "path") || getIdentName(member) != "" {
		t.Error("an expression matched an unrelated variable")
	}
	if _, ok := getStringLiteral(title); ok {
		t.Error("a variable was read as a string literal")
	}
	if _, ok := getStringLiteral(factory.NewLiteral(5, types.Int(1))); ok {
		t.Error("an integer was read as a string literal")
	}
	if isStageCall(title) || isStageCall(factory.NewCall(6, "top", key)) || isStageCall(member) {
		t.Error("a variable, global call or non-stage member was read as a stage")
	}
}

func TestRejectedExpressionKeepsTheDiagnosticAndEmptyGroup(t *testing.T) {
	factory := ast.NewExprFactory()
	c := converter{sink: &sink{source: ast.NewSourceInfo(nil), text: newQueryText("true")}}
	node := c.convert(factory.NewLiteral(1, types.Bool(true)))
	if node.Operator != searchquery.OperatorAnd || len(node.Children) != 0 || len(c.problems) != 1 || c.problems[0].Message != messageCondition {
		t.Errorf("invalid condition = %+v, %+v", node, c.problems)
	}
}

func TestInvalidStageArgumentRetainsItsPosition(t *testing.T) {
	factory := ast.NewExprFactory()
	c := converter{sink: &sink{source: ast.NewSourceInfo(nil), text: newQueryText("size")}}
	arg := convertArg(&c, factory.NewIdent(1, "size"))
	if arg.Position != searchquery.StartPosition() || len(c.problems) != 1 || c.problems[0].Position != arg.Position || c.problems[0].Message != messageStageLiteral {
		t.Errorf("stage argument = %+v, %+v", arg, c.problems)
	}
}

func TestAnUnsupportedNameHasNoAttributeOrComparison(t *testing.T) {
	if attribute, ok := getAttribute("path"); ok || attribute != 0 {
		t.Errorf("path attribute = %v, %v", attribute, ok)
	}
	if comparison, ok := getComparison("date"); ok || comparison != 0 {
		t.Errorf("date comparison = %v, %v", comparison, ok)
	}
	if got := getIdentMessage("unknown"); got != messageCondition {
		t.Errorf("unknown identifier message = %q", got)
	}
}

func TestComparisonOperandsRejectNonValues(t *testing.T) {
	factory := ast.NewExprFactory()
	c := comparer{sink: &sink{source: ast.NewSourceInfo(nil), text: newQueryText("title")}}
	for _, expr := range []ast.Expr{factory.NewIdent(1, "title"), factory.NewLiteral(2, types.Uint(4))} {
		if value, ok := c.getValue(expr); ok || value != (searchquery.Value{}) {
			t.Errorf("expression %d = %+v, %v, want no value", expr.ID(), value, ok)
		}
	}
}
