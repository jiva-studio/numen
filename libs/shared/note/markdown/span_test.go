package markdown

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestFindSpanReturnsTheLinesOfAKey(t *testing.T) {
	for name, c := range map[string]struct {
		text    string
		key     string
		node    *yaml.Node
		wantEnd int
	}{
		"the first of two equal keys": {
			text: "a: 1\nb: 2\n", key: "k", wantEnd: 5,
			node: &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
				{Value: "x", Line: 1, Column: 1},
				{Value: "k", Line: 1, Column: 4},
				{Value: "k", Line: 1, Column: 1},
				{Value: "1", Line: 1, Column: 4},
				{Value: "k", Line: 2, Column: 1},
				{Value: "2", Line: 2, Column: 4},
			}},
		},
		"a value without a line": {
			text: "a: 1\nb: 2\n", key: "a", wantEnd: 5,
			node: &yaml.Node{Content: []*yaml.Node{
				{Value: "a", Line: 1, Column: 1},
				{Kind: yaml.ScalarNode, Line: 0},
			}},
		},
		"a mapping that ends after the next key": {
			text: "a: 1\nb: 2\n", key: "a", wantEnd: 5,
			node: &yaml.Node{Content: []*yaml.Node{
				{Value: "a", Line: 1, Column: 1},
				{Kind: yaml.MappingNode, Line: 5},
				{Value: "b", Line: 2, Column: 1},
				{Kind: yaml.ScalarNode, Line: 2},
			}},
		},
		"a scalar with a line that belongs to the next key": {
			text: "a: |\n  indented\nb: 2\n", key: "a", wantEnd: 5,
			node: &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
				{Value: "a", Line: 1, Column: 1},
				{Kind: yaml.ScalarNode, Line: 1},
				{Value: "b", Line: 2, Column: 1},
				{Kind: yaml.ScalarNode, Line: 3},
			}},
		},
		"a comment before the next key": {
			text: "a: 1\n# comment\nb: 2\n", key: "a", wantEnd: 5,
			node: &yaml.Node{Content: []*yaml.Node{
				{Value: "a", Line: 1, Column: 1},
				{Kind: yaml.ScalarNode, Line: 1, Column: 4},
				{Value: "b", Line: 3, Column: 1},
				{Kind: yaml.ScalarNode, Line: 3, Column: 4},
			}},
		},
		"a value that ends after the text": {
			text: "a: 1\nb: 2\n", key: "a", wantEnd: 10,
			node: &yaml.Node{Content: []*yaml.Node{
				{Value: "a", Line: 1, Column: 1},
				{Kind: yaml.MappingNode, Line: 10},
			}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			front := &yamlBlock{text: []byte(c.text)}
			if start, end, ok := front.findSpan(c.node, c.key); !ok || start != 0 || end != c.wantEnd {
				t.Errorf("findSpan(%s) = (%d, %d, %v), want (0, %d, true)", c.key, start, end, ok, c.wantEnd)
			}
		})
	}
}

func TestFindSpanFindsNoKeyOutsideTheMapping(t *testing.T) {
	front := &yamlBlock{text: []byte("a: 1\nb: 2\n")}
	for name, c := range map[string]struct {
		node *yaml.Node
		key  string
	}{
		"no mapping":            {nil, "a"},
		"a key without a value": {&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Value: "a", Line: 1, Column: 1}}}, "a"},
		"a missing key": {
			&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Value: "a", Line: 1, Column: 1}, {Value: "1", Line: 1}}},
			"missing",
		},
		"a key on line 0":                {&yaml.Node{Content: []*yaml.Node{{Value: "a", Line: 0}, {Value: "1", Line: 1}}}, "a"},
		"a key on a line after the last": {&yaml.Node{Content: []*yaml.Node{{Value: "a", Line: 3}, {Value: "1", Line: 3}}}, "a"},
	} {
		t.Run(name, func(t *testing.T) {
			if start, end, ok := front.findSpan(c.node, c.key); start != 0 || end != 0 || ok {
				t.Errorf("findSpan(%s) = (%d, %d, %v), want (0, 0, false)", c.key, start, end, ok)
			}
		})
	}
}

func TestFindSpanIncludesASequenceWithoutIndent(t *testing.T) {
	front := reopen(t, "---\ntags:\n- a\n- b\n---\n").front
	mapping, err := front.readMapping()
	if err != nil {
		t.Fatalf("readMapping: %v", err)
	}
	if start, end, ok := front.findSpan(mapping, "tags"); !ok || start != 0 || end != len(front.text) {
		t.Errorf("findSpan(tags) = (%d, %d, %v), want (0, %d, true)", start, end, ok, len(front.text))
	}
}

func TestEndLineIsZeroForANodeWithoutALine(t *testing.T) {
	front := &yamlBlock{text: []byte("a: 1\nb: 2\n")}
	lines := getLineOffsets(front.text)
	for name, node := range map[string]*yaml.Node{
		"no node":  nil,
		"a scalar": {Line: 0},
		"a mapping": {
			Kind:    yaml.MappingNode,
			Line:    0,
			Content: []*yaml.Node{{Line: 1, Column: 1}, {Kind: yaml.MappingNode, Line: 2}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := front.endLine(lines, node, 1); got != 0 {
				t.Errorf("endLine = %d, want 0", got)
			}
		})
	}
}

func TestEndLineOfMappingIsTheLastLineOfItsValues(t *testing.T) {
	front := &yamlBlock{text: []byte("a: 1\nb: 2\n")}
	lines := getLineOffsets(front.text)
	for name, c := range map[string]struct {
		content []*yaml.Node
		want    int
	}{
		"a key without a value": {[]*yaml.Node{{Kind: yaml.ScalarNode, Line: 1, Column: 1}}, 1},
		"the first value is last": {[]*yaml.Node{
			{Kind: yaml.ScalarNode, Line: 1, Column: 1},
			{Kind: yaml.MappingNode, Line: 4},
			{Kind: yaml.ScalarNode, Line: 2, Column: 1},
			{Kind: yaml.MappingNode, Line: 3},
		}, 4},
		"a key after its value": {[]*yaml.Node{
			{Line: 1, Column: 1},
			{Kind: yaml.MappingNode, Line: 1},
			{Line: 10, Column: 1},
			{Kind: yaml.MappingNode, Line: 3},
		}, 3},
	} {
		t.Run(name, func(t *testing.T) {
			node := &yaml.Node{Kind: yaml.MappingNode, Line: 1, Content: c.content}
			if got := front.endLineOfMapping(lines, node); got != c.want {
				t.Errorf("endLineOfMapping = %d, want %d", got, c.want)
			}
		})
	}
}

func TestEndLineOfScalarIsTheLastIndentedLine(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want int
	}{
		"a blank line inside and a key after": {"a: |\n  x\n\n b\nc: 2\n  d: 3\n", 4},
		"the end of the text":                 {"a: |\n  x\n", 2},
	} {
		t.Run(name, func(t *testing.T) {
			front := &yamlBlock{text: []byte(c.text)}
			got := front.endLineOfScalar(getLineOffsets(front.text), &yaml.Node{Kind: yaml.ScalarNode, Line: 1}, 1)
			if got != c.want {
				t.Errorf("endLineOfScalar = %d, want %d", got, c.want)
			}
		})
	}
}
