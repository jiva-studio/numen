package celquery

import (
	"errors"
	"strings"
	"testing"

	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"
	"cel.dev/cel-go/common/overloads"
	"cel.dev/cel-go/common/types"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

func parseRaw(text string) (searchquery.RawNode, error) {
	return NewParser(searchquery.DefaultLimits()).ParseQuery(text, searchquery.GetBuiltinCatalog())
}

func parseRawWithCatalog(text string, catalog searchquery.Catalog) (searchquery.RawNode, error) {
	return NewParser(searchquery.DefaultLimits()).ParseQuery(text, catalog)
}

func mustParseProblems(t *testing.T, text string) []searchquery.Problem {
	t.Helper()
	_, err := parseRaw(text)
	pe, ok := errors.AsType[*searchquery.ParseError](err)
	if !ok {
		t.Fatalf("%q returned %v, want *searchquery.ParseError", text, err)
	}
	return pe.Problems
}

func TestCheckMessages(t *testing.T) {
	catalog := searchquery.Catalog{
		Functions: []searchquery.Function{
			{Name: "noArgs"},
			{Name: "oneArg", Args: []searchquery.ValueType{searchquery.TypeString}},
		},
	}

	if got := getCheckMessage("something completely unrelated", catalog); got != messageWrongType {
		t.Errorf("unmatched message = %q, want %q", got, messageWrongType)
	}
	if got := getCheckMessage("found no matching overload for '_+_' applied to '(string, int)'", catalog); got != "The values on both sides of + do not fit together" {
		t.Errorf("operator overload = %q", got)
	}
	if got := getCheckMessage("found no matching overload for 'unknownFn' applied to '(int)'", catalog); got != messageWrongType {
		t.Errorf("unknown fn overload = %q, want %q", got, messageWrongType)
	}
	if got := getCheckMessage("found no matching overload for 'noArgs' applied to '(int)'", catalog); got != "noArgs takes nothing in its parentheses" {
		t.Errorf("noArgs overload = %q", got)
	}
	if got := getCheckMessage("found no matching overload for 'oneArg' applied to '(int)'", catalog); got != "oneArg takes one text in quotes" {
		t.Errorf("oneArg overload = %q", got)
	}
}

func TestCompareHelpersAndParserCases(t *testing.T) {
	// getAttribute
	if attr, ok := getAttribute(searchquery.VariableTitle); !ok || attr != searchquery.AttributeTitle {
		t.Errorf("getAttribute(title) = (%v, %v)", attr, ok)
	}
	if attr, ok := getAttribute(searchquery.VariableNoteType); !ok || attr != searchquery.AttributeNoteType {
		t.Errorf("getAttribute(noteType) = (%v, %v)", attr, ok)
	}
	if attr, ok := getAttribute(searchquery.VariableModified); !ok || attr != searchquery.AttributeModified {
		t.Errorf("getAttribute(modified) = (%v, %v)", attr, ok)
	}
	if attr, ok := getAttribute(searchquery.VariableSize); !ok || attr != searchquery.AttributeSize {
		t.Errorf("getAttribute(size) = (%v, %v)", attr, ok)
	}
	if _, ok := getAttribute("unknown"); ok {
		t.Error("getAttribute(unknown) = true, want false")
	}

	// isAttributeOperand
	if isAttributeOperand(searchquery.AttributeTitle, searchquery.ComparisonEqual, searchquery.Value{Kind: searchquery.ValueInt}) {
		t.Error("AttributeTitle with ValueInt should be false")
	}
	if isAttributeOperand(searchquery.AttributeTitle, searchquery.ComparisonLess, searchquery.Value{Kind: searchquery.ValueString}) {
		t.Error("AttributeTitle with ComparisonLess should be false")
	}
	if !isAttributeOperand(searchquery.AttributeNoteType, searchquery.ComparisonEqual, searchquery.Value{Kind: searchquery.ValueString}) {
		t.Error("AttributeNoteType with ValueString == should be true")
	}
	if isAttributeOperand(searchquery.AttributeModified, searchquery.ComparisonLess, searchquery.Value{Kind: searchquery.ValueString}) {
		t.Error("AttributeModified with ValueString should be false")
	}
	if isAttributeOperand(searchquery.AttributeSize, searchquery.ComparisonGreater, searchquery.Value{Kind: searchquery.ValueString}) {
		t.Error("AttributeSize with ValueString should be false")
	}

	// getMethodComparison
	if got := getMethodComparison(overloads.StartsWith); got != searchquery.ComparisonStartsWith {
		t.Errorf("StartsWith = %v", got)
	}
	if got := getMethodComparison(overloads.EndsWith); got != searchquery.ComparisonEndsWith {
		t.Errorf("EndsWith = %v", got)
	}
	if got := getMethodComparison(overloads.Contains); got != searchquery.ComparisonSubstring {
		t.Errorf("Contains = %v", got)
	}

	// Valid comparisons: reversed operands, methods, property values of all literal kinds, text lists.
	validQueries := []struct {
		query string
		check func(t *testing.T, node searchquery.RawNode)
	}{
		{
			query: `date("2026-01-01") < modified`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Attribute != searchquery.AttributeModified || node.Leaf.Comparison != searchquery.ComparisonGreater {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
		{
			query: `title.startsWith("A")`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Comparison != searchquery.ComparisonStartsWith || node.Leaf.Operands[0].Text != "A" {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
		{
			query: `title.endsWith("Z")`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Comparison != searchquery.ComparisonEndsWith || node.Leaf.Operands[0].Text != "Z" {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
		{
			query: `title.contains("M")`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Comparison != searchquery.ComparisonSubstring || node.Leaf.Operands[0].Text != "M" {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
		{
			query: `title in ["one", "two"]`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Attribute != searchquery.AttributeTitle || len(node.Leaf.Operands) != 2 || node.Leaf.Operands[0].Text != "one" || node.Leaf.Operands[1].Text != "two" {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
		{
			query: `noteType in ["essay", "book"]`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Attribute != searchquery.AttributeNoteType || len(node.Leaf.Operands) != 2 {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
		{
			query: `property("s") == "v"`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Operands[0].Kind != searchquery.ValueString || node.Leaf.Operands[0].Text != "v" {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
		{
			query: `property("d") == 3.5`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Operands[0].Kind != searchquery.ValueDouble || node.Leaf.Operands[0].Double != 3.5 {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
		{
			query: `property("b") == true`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Operands[0].Kind != searchquery.ValueBool || !node.Leaf.Operands[0].Bool {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
		{
			query: `property("n") == null`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Operands[0].Kind != searchquery.ValueNull {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
		{
			query: `size > 10`,
			check: func(t *testing.T, node searchquery.RawNode) {
				if node.Leaf.Comparison != searchquery.ComparisonGreater || node.Leaf.Operands[0].Int != 10 {
					t.Errorf("got %+v", node.Leaf)
				}
			},
		},
	}
	for _, tc := range validQueries {
		node, err := parseRaw(tc.query)
		if err != nil {
			t.Fatalf("parseRaw(%q) unexpected error: %v", tc.query, err)
		}
		tc.check(t, node)
	}

	// Rejected comparisons / methods / literals.
	rejected := []struct {
		query string
		want  string
	}{
		{`path == "a"`, messagePath},
		{`path.contains("a")`, messagePath},
		{`path.startsWith(title)`, messagePath},
		{`title.startsWith(path)`, messageTitle},
		{`kind == title`, messageKind},
		{`kind < "note"`, messageKind},
		{`kind in [title]`, messageKind},
		{`title in [path]`, messageTitle},
		{`title == path`, messageTitle},
		{`property(title) == "x"`, messageProperty},
		{`hasProperty(title)`, "hasProperty and hasHeading take a string literal"},
		{`modified == date(title)`, messageDate},
		{`meaning(title)`, "takes a string literal"},
		{`kind`, messageKind},
	}
	for _, tc := range rejected {
		probs := mustParseProblems(t, tc.query)
		found := false
		for _, p := range probs {
			if strings.Contains(p.Message, tc.want) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("query %q problems = %+v, want message containing %q", tc.query, probs, tc.want)
		}
	}
}

func TestTextAndScanHelpers(t *testing.T) {
	qt := newQueryText("ab\ncd  \n")
	if got := qt.getPosition(0); got != (searchquery.Position{Line: 1, Column: 1}) {
		t.Errorf("getPosition(0) = %+v", got)
	}
	if got := qt.getPosition(3); got != (searchquery.Position{Line: 2, Column: 1}) {
		t.Errorf("getPosition(3) = %+v", got)
	}
	if got := qt.getRune(-1); got != 0 {
		t.Errorf("getRune(-1) = %v, want 0", got)
	}
	if got := qt.getRune(len(qt.runes)); got != 0 {
		t.Errorf("getRune(len) = %v, want 0", got)
	}
	if got := qt.getLastRuneOffset(); got != 4 {
		t.Errorf("getLastRuneOffset = %d, want 4", got)
	}
	blank := newQueryText("   ")
	if got := blank.getLastRuneOffset(); got != -1 {
		t.Errorf("blank.getLastRuneOffset = %d, want -1", got)
	}

	// findNameStart
	callText := newQueryText("  my_fn1 (x) + (y)")
	if got := callText.findNameStart(0); got != 0 {
		t.Errorf("findNameStart non-paren = %d, want 0", got)
	}
	if got := callText.findNameStart(9); got != 2 {
		t.Errorf("findNameStart('(' after my_fn1) = %d, want 2", got)
	}
	if got := callText.findNameStart(15); got != 15 {
		t.Errorf("findNameStart('(' after '+ ') = %d, want 15", got)
	}
	if isNameRune('é') {
		t.Error("isNameRune('é') = true, want false (non-ASCII)")
	}
	if !isNameRune('_') || !isNameRune('a') || !isNameRune('9') {
		t.Error("isNameRune failed for ASCII name runes")
	}

	// scanText: balanced parens, extra close paren, triple-quoted strings with escapes and unclosed triple-quoted strings.
	s1 := scanText(newQueryText(`("""hello \"world\" """))`))
	if len(s1.unclosedQuotes) != 0 || len(s1.openParens) != 0 || len(s1.closeParens) != 1 {
		t.Errorf("s1 = %+v", s1)
	}
	s2 := scanText(newQueryText(`"""unclosed triple`))
	if len(s2.unclosedQuotes) != 1 || s2.unclosedQuotes[0] != 0 {
		t.Errorf("s2 = %+v", s2)
	}
	if isTripleQuote([]rune(`""`), 0) {
		t.Error("isTripleQuote on length 2 = true, want false")
	}
	if isTripleQuote([]rune(`""x`), 0) {
		t.Error("isTripleQuote on '\"\"x' = true, want false")
	}
	if !isTripleQuote([]rune(`"""`), 0) {
		t.Error("isTripleQuote on '\"\"\"' = false, want true")
	}
}

func TestSyntaxDiagnosisAndSpanHelpers(t *testing.T) {
	sp := span{start: 2, end: 5}
	if !sp.hasOffset(2) || !sp.hasOffset(5) || sp.hasOffset(1) || sp.hasOffset(6) {
		t.Errorf("span.hasOffset boundary failed")
	}
	if !isWordRune('_') || !isWordRune('a') || !isWordRune('1') || isWordRune(' ') {
		t.Error("isWordRune failed")
	}
	qt := newQueryText("line1\nline2")
	if !isInsideAny(qt, []span{{start: 6, end: 10}}, searchquery.Position{Line: 2, Column: 1}) {
		t.Error("isInsideAny(line 2 col 1) = false, want true")
	}
	if isInsideAny(qt, []span{{start: 6, end: 10}}, searchquery.Position{Line: 1, Column: 1}) {
		t.Error("isInsideAny(line 1 col 1) = true, want false")
	}

	// Quoted string starting right after "in" -> unclosed quote, not "quote missing before in".
	probs := mustParseProblems(t, `title in"abc`)
	if len(probs) == 0 || probs[0].Message != messageQuoteUnclosed {
		t.Errorf(`title in"abc problems = %+v, want %q`, probs, messageQuoteUnclosed)
	}

	// Lexer errors with tab-separated non-ASCII words and mixed symbol/word runs.
	probs2 := mustParseProblems(t, "привет\tмир & #")
	if len(probs2) < 2 {
		t.Errorf("lexer runs problems = %+v, want >= 2", probs2)
	}

	// Unclosed quote followed by unknown name on next line (unknown name outside quoted span is still reported).
	probs3 := mustParseProblems(t, "title == \"unclosed\nunknownVar == 1")
	hasUnclosed, hasUnknown := false, false
	for _, p := range probs3 {
		if p.Message == messageQuoteUnclosed {
			hasUnclosed = true
		}
		if strings.Contains(p.Message, "Unknown name unknownVar") {
			hasUnknown = true
		}
	}
	if !hasUnclosed || !hasUnknown {
		t.Errorf("multiline unclosed + unknown problems = %+v", probs3)
	}

	// Trailing operator at end of query, unexpected token, unopened paren, unclosed paren.
	for _, tc := range []struct {
		query string
		want  string
	}{
		{`title ==`, "A condition must follow =="},
		{`title == "a")`, messageParenUnopened},
		{`(title == "a"`, messageParenUnclosed},
		{`title == "a" .`, messageTrailingDot},
		{`title == "a" title == "b"`, "Join the conditions"},
		{`title == ]`, "is not expected here"},
	} {
		ps := mustParseProblems(t, tc.query)
		ok := false
		for _, p := range ps {
			if strings.Contains(p.Message, tc.want) {
				ok = true
				break
			}
		}
		if !ok {
			t.Errorf("syntax query %q problems = %+v, want %q", tc.query, ps, tc.want)
		}
	}
}

func TestProblemsNameWalkAndFunctionHelpers(t *testing.T) {
	if !isOperator(operators.NotStrictlyFalse) {
		t.Error("isOperator(NotStrictlyFalse) = false, want true")
	}

	// Unknown names inside list, variable called as function, unknown stage on call, unknown method on ident.
	for _, tc := range []struct {
		query string
		want  string
	}{
		{`title in [ghost]`, "Unknown name ghost"},
		{`title()`, "Unknown function title"},
		{`meaning("a").bogusStage(1)`, "Unknown stage bogusStage"},
		{`unknownVar.bogusMethod("a")`, "Unknown name unknownVar"},
		{`title.bogusMethod("a")`, "Unknown function bogusMethod"},
		{`unknownFn("a").bogusStage(1)`, "Unknown function unknownFn"},
	} {
		ps := mustParseProblems(t, tc.query)
		ok := false
		for _, p := range ps {
			if strings.Contains(p.Message, tc.want) {
				ok = true
				break
			}
		}
		if !ok {
			t.Errorf("nameWalk query %q problems = %+v, want %q", tc.query, ps, tc.want)
		}
	}

	// getArgument direct checks for non-literal and wrong type.
	factory := ast.NewExprFactory()
	identExpr := factory.NewIdent(1, "x")
	if _, ok := getArgument(identExpr, "a", searchquery.TypeString); ok {
		t.Error("getArgument(ident) = true, want false")
	}
	strExpr := factory.NewLiteral(2, types.String("hi"))
	if _, ok := getArgument(strExpr, "a", searchquery.TypeInt); ok {
		t.Error("getArgument(string, TypeInt) = true, want false")
	}
	if arg, ok := getArgument(strExpr, "a", searchquery.TypeString); !ok || arg.String != "hi" {
		t.Errorf("getArgument(string, TypeString) = (%+v, %v)", arg, ok)
	}
	boolExpr := factory.NewLiteral(3, types.Bool(true))
	if arg, ok := getArgument(boolExpr, "flag", searchquery.TypeBool); !ok || !arg.Bool {
		t.Errorf("getArgument(bool, TypeBool) = (%+v, %v)", arg, ok)
	}

	// Plugin function with non-literal argument and mismatched ArgNames.
	cat := searchquery.GetBuiltinCatalog()
	cat.Functions = append(cat.Functions,
		searchquery.Function{
			PluginID: "plug",
			Name:     "plugFn",
			Args:     []searchquery.ValueType{searchquery.TypeString},
			ArgNames: []string{"arg"},
			Result:   searchquery.TypeBool,
		},
		searchquery.Function{
			PluginID: "plug",
			Name:     "noArgNames",
			Args:     []searchquery.ValueType{searchquery.TypeString},
			ArgNames: nil,
			Result:   searchquery.TypeBool,
		},
	)
	if _, err := parseRawWithCatalog(`plugFn(title)`, cat); err == nil {
		t.Error("plugFn(title) should fail with non-literal argument")
	}
	if _, err := parseRawWithCatalog(`noArgNames("x")`, cat); err == nil {
		t.Error("noArgNames should fail when ArgNames is shorter than Args")
	}
	if node, err := parseRawWithCatalog(`plugFn("ok")`, cat); err != nil || node.Leaf.Call.Function != "plugFn" {
		t.Errorf(`plugFn("ok") = (%+v, %v)`, node, err)
	}
}
