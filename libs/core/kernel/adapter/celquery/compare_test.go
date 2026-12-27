package celquery

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

func parseRawQuery(text string) (searchquery.RawNode, error) {
	return NewParser(searchquery.DefaultLimits()).ParseQuery(text, searchquery.GetBuiltinCatalog())
}

func TestGetAttributeReturnsTheAttributeOfAVariable(t *testing.T) {
	for name, want := range map[string]searchquery.Attribute{
		searchquery.VariableTitle:    searchquery.AttributeTitle,
		searchquery.VariableNoteType: searchquery.AttributeNoteType,
		searchquery.VariableModified: searchquery.AttributeModified,
		searchquery.VariableSize:     searchquery.AttributeSize,
	} {
		if got, ok := getAttribute(name); !ok || got != want {
			t.Errorf("getAttribute(%s) = %v, %v, want %v", name, got, ok, want)
		}
	}
	if _, ok := getAttribute("unknown"); ok {
		t.Error("getAttribute(unknown) = true, want false")
	}
}

func TestAnAttributeAcceptsOnlyValuesOfItsKind(t *testing.T) {
	tests := []struct {
		attribute  searchquery.Attribute
		comparison searchquery.Comparison
		kind       searchquery.ValueKind
		want       bool
	}{
		{searchquery.AttributeNoteType, searchquery.ComparisonEqual, searchquery.ValueString, true},
		{searchquery.AttributeTitle, searchquery.ComparisonEqual, searchquery.ValueInt, false},
		{searchquery.AttributeTitle, searchquery.ComparisonLess, searchquery.ValueString, false},
		{searchquery.AttributeModified, searchquery.ComparisonLess, searchquery.ValueString, false},
		{searchquery.AttributeSize, searchquery.ComparisonGreater, searchquery.ValueString, false},
	}
	for _, test := range tests {
		if got := isAttributeOperand(test.attribute, test.comparison, searchquery.Value{Kind: test.kind}); got != test.want {
			t.Errorf("isAttributeOperand(%v, %v, %v) = %v, want %v", test.attribute, test.comparison, test.kind, got, test.want)
		}
	}
}

func TestAComparisonParsesToItsAttributeAndOperands(t *testing.T) {
	tests := []struct {
		query string
		ok    func(node searchquery.RawNode) bool
	}{
		{
			query: `date("2026-01-01") < modified`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Attribute == searchquery.AttributeModified && node.Leaf.Comparison == searchquery.ComparisonGreater
			},
		},
		{
			query: `title.startsWith("A")`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Comparison == searchquery.ComparisonStartsWith && node.Leaf.Operands[0].Text == "A"
			},
		},
		{
			query: `title.endsWith("Z")`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Comparison == searchquery.ComparisonEndsWith && node.Leaf.Operands[0].Text == "Z"
			},
		},
		{
			query: `title.contains("M")`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Comparison == searchquery.ComparisonSubstring && node.Leaf.Operands[0].Text == "M"
			},
		},
		{
			query: `title in ["one", "two"]`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Attribute == searchquery.AttributeTitle && len(node.Leaf.Operands) == 2 && node.Leaf.Operands[0].Text == "one" && node.Leaf.Operands[1].Text == "two"
			},
		},
		{
			query: `noteType in ["essay", "book"]`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Attribute == searchquery.AttributeNoteType && len(node.Leaf.Operands) == 2
			},
		},
		{
			query: `property("s") == "v"`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Operands[0].Kind == searchquery.ValueString && node.Leaf.Operands[0].Text == "v"
			},
		},
		{
			query: `property("d") == 3.5`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Operands[0].Kind == searchquery.ValueDouble && node.Leaf.Operands[0].Double == 3.5
			},
		},
		{
			query: `property("b") == true`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Operands[0].Kind == searchquery.ValueBool && node.Leaf.Operands[0].Bool
			},
		},
		{
			query: `property("n") == null`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Operands[0].Kind == searchquery.ValueNull
			},
		},
		{
			query: `size > 10`,
			ok: func(node searchquery.RawNode) bool {
				return node.Leaf.Comparison == searchquery.ComparisonGreater && node.Leaf.Operands[0].Int == 10
			},
		},
	}
	for _, tc := range tests {
		node, err := parseRawQuery(tc.query)
		if err != nil {
			t.Fatalf("parseRawQuery(%q) unexpected error: %v", tc.query, err)
		}
		if !tc.ok(node) {
			t.Errorf("parseRawQuery(%q) got %+v", tc.query, node.Leaf)
		}
	}
}

func TestAComparisonOutsideTheLanguageIsReported(t *testing.T) {
	tests := []struct {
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
		{`meaning(title)`, "takes a text in quotes"},
		{`kind`, messageKind},
	}
	for _, test := range tests {
		checkProblem(t, test.query, test.want)
	}
}
