package markdown

import (
	"errors"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRenderIndentsANestedMappingByTwoSpaces(t *testing.T) {
	nested := &yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "outer"},
			{
				Kind: yaml.MappingNode,
				Content: []*yaml.Node{
					{Kind: yaml.ScalarNode, Value: "inner"},
					{Kind: yaml.ScalarNode, Value: "val"},
				},
			},
		},
	}
	rendered, err := render(nested)
	if err != nil || rendered != "outer:\n  inner: val\n" {
		t.Fatalf("render(nested) = (%q, %v), want %q", rendered, err, "outer:\n  inner: val\n")
	}
}

func TestFindPairAndValueOfFindNothingWithoutAKeyAndAValue(t *testing.T) {
	for name, node := range map[string]*yaml.Node{
		"a sequence":            {Kind: yaml.SequenceNode, Content: []*yaml.Node{{Value: "k"}, {Value: "v"}}},
		"a key without a value": {Kind: yaml.MappingNode, Content: []*yaml.Node{{Value: "k"}}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := findPair(node, "k"); got.name != nil || got.value != nil {
				t.Errorf("findPair = %+v, want empty", got)
			}
			if got := valueOf(node, "k"); got != nil {
				t.Errorf("valueOf = %+v, want nil", got)
			}
		})
	}
}

func TestFindPairAndValueOfSkipAValueEqualToTheKey(t *testing.T) {
	node := &yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "k1"},
			{Kind: yaml.ScalarNode, Value: "k2"},
			{Kind: yaml.ScalarNode, Value: "k2"},
			{Kind: yaml.ScalarNode, Value: "v2"},
		},
	}
	if got := findPair(node, "k2"); got.value == nil || got.value.Value != "v2" {
		t.Errorf("findPair(k2) = %+v, want v2", got)
	}
	if got := valueOf(node, "k2"); got == nil || got.Value != "v2" {
		t.Errorf("valueOf(k2) = %+v, want v2", got)
	}
}

func TestAppendKeyOpensABlockOnlyInANoteWithoutFrontmatter(t *testing.T) {
	empty := &yamlBlock{eol: "\n"}
	if err := empty.appendKey(nil, []byte("\n")); err != nil || string(empty.open) != "---\n" {
		t.Errorf("appendKey to an empty block = %v, open = %q, want the delimiter", err, empty.open)
	}

	existing := &yamlBlock{text: []byte("a: 1\n"), eol: "\n"}
	mapping, err := existing.readMapping()
	if err != nil || mapping == nil {
		t.Fatalf("readMapping: %v", err)
	}
	if err := existing.appendKey(mapping, []byte("b: 2\n")); err != nil {
		t.Fatalf("appendKey to an existing mapping: %v", err)
	}
	if len(existing.open) != 0 {
		t.Errorf("appendKey to an existing mapping added the delimiter %q", existing.open)
	}
}

func TestSetIdentifierKeepsTheOpeningDelimiter(t *testing.T) {
	d := &Document{front: &yamlBlock{open: []byte("---\n"), closeDelimiter: []byte("---\n"), eol: "\r\n"}}
	if err := d.Frontmatter().SetIdentifier("01J8"); err != nil {
		t.Fatalf("SetIdentifier: %v", err)
	}
	if string(d.front.open) != "---\n" {
		t.Errorf("the opening delimiter became %q", d.front.open)
	}
}

func TestSetIdentifierStartsALineAfterACommentWithoutABreak(t *testing.T) {
	d := &Document{front: &yamlBlock{open: []byte("---\n"), text: []byte("#"), closeDelimiter: []byte("---\n"), eol: "\n"}}
	if err := d.Frontmatter().SetIdentifier("01J8"); err != nil {
		t.Fatalf("SetIdentifier: %v", err)
	}
	if id, ok := d.Frontmatter().GetIdentifier(); !ok || id != "01J8" {
		t.Errorf("GetIdentifier = (%q, %v), want 01J8", id, ok)
	}
}

func TestGetNodeIndentReadsTheLineOfTheFirstKey(t *testing.T) {
	front := &yamlBlock{text: []byte("  a: 1\n")}
	for name, c := range map[string]struct {
		node *yaml.Node
		want string
	}{
		"no keys":               {&yaml.Node{Kind: yaml.MappingNode}, ""},
		"an indented key":       {&yaml.Node{Content: []*yaml.Node{{Line: 1}}}, "  "},
		"line 0":                {&yaml.Node{Content: []*yaml.Node{{Line: 0}}}, ""},
		"a line after the last": {&yaml.Node{Content: []*yaml.Node{{Line: 2}}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := front.getNodeIndent(c.node); got != c.want {
				t.Errorf("getNodeIndent = %q, want %q", got, c.want)
			}
		})
	}
}

func TestAddIndentToLinesSkipsBlankLines(t *testing.T) {
	for text, want := range map[string]string{
		"x":         "  x",
		"\na\n \nb": "\n  a\n \n  b",
	} {
		if got := string(addIndentToLines([]byte(text), "  ")); got != want {
			t.Errorf("addIndentToLines(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestReadMappingReturnsTheSameNodeAgain(t *testing.T) {
	front := &yamlBlock{text: []byte("a: 1\n")}
	first, err := front.readMapping()
	if err != nil || first == nil {
		t.Fatalf("readMapping: %v", err)
	}
	second, err := front.readMapping()
	if err != nil || first != second {
		t.Errorf("readMapping did not return the cached node: %p and %p, %v", first, second, err)
	}
}

func TestReadMappingRejectsTextThatIsNotAMapping(t *testing.T) {
	for name, text := range map[string]string{
		"invalid YAML": "[",
		"a sequence":   "- item\n",
	} {
		t.Run(name, func(t *testing.T) {
			front := &yamlBlock{text: []byte(text)}
			if _, err := front.readMapping(); !errors.Is(err, ErrUnreadable) {
				t.Errorf("readMapping(%q) = %v, want ErrUnreadable", text, err)
			}
		})
	}
}

func TestGetWritableNodeRejectsUnreadableFrontmatter(t *testing.T) {
	front := &yamlBlock{text: []byte(": bad")}
	if node, err := front.getWritableNode(); node != nil || !errors.Is(err, ErrUnreadable) {
		t.Errorf("getWritableNode = (%v, %v), want (nil, ErrUnreadable)", node, err)
	}
}

func TestHasAnchorFindsAnAnchorAndAnAlias(t *testing.T) {
	if hasAnchor(nil) {
		t.Error("hasAnchor(nil) = true")
	}
	if !hasAnchor(&yaml.Node{Kind: yaml.ScalarNode, Anchor: "a"}) {
		t.Error("hasAnchor(anchor) = false")
	}
	if !hasAnchor(&yaml.Node{Kind: yaml.AliasNode}) {
		t.Error("hasAnchor(alias) = false")
	}
}

func TestIsFlowCollectionIsTrueOnlyForACollection(t *testing.T) {
	if isFlowCollection(nil) {
		t.Error("isFlowCollection(nil) = true")
	}
	if isFlowCollection(&yaml.Node{Kind: yaml.ScalarNode, Style: yaml.FlowStyle}) {
		t.Error("isFlowCollection(scalar) = true")
	}
	if !isFlowCollection(&yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}) {
		t.Error("isFlowCollection(flow sequence) = false")
	}
}

func TestHasFlowStyleFindsAFlowCollectionInside(t *testing.T) {
	tree := &yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.MappingNode},
			{Kind: yaml.MappingNode, Style: yaml.FlowStyle},
		},
	}
	if !hasFlowStyle(tree) {
		t.Error("hasFlowStyle = false for a sequence with a flow mapping")
	}
}

func TestIsNullValueNeedsAScalarWithTheNullTag(t *testing.T) {
	if isNullValue(&yaml.Node{Kind: yaml.MappingNode, Tag: "!!null", Value: ""}) {
		t.Error("isNullValue(mapping) = true")
	}
	if isNullValue(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: ""}) {
		t.Error("isNullValue(!!str) = true")
	}
}
