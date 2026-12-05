package markdown

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type failingYAMLMarshaler struct{}

func (failingYAMLMarshaler) MarshalYAML() (any, error) {
	return nil, errors.New("marshal failed")
}

func TestFrontmatterInternalHelpersAndBoundaries(t *testing.T) {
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

	if got := findPair(&yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{{Value: "k"}, {Value: "v"}}}, "k"); got.name != nil || got.value != nil {
		t.Fatalf("pair on SequenceNode = %+v, want empty", got)
	}
	if got := findPair(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Value: "k"}}}, "k"); got.name != nil {
		t.Fatalf("pair on odd Content = %+v, want empty", got)
	}
	pairMap := &yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "k1"},
			{Kind: yaml.ScalarNode, Value: "k2"},
			{Kind: yaml.ScalarNode, Value: "k2"},
			{Kind: yaml.ScalarNode, Value: "v2"},
		},
	}
	if got := findPair(pairMap, "k2"); got.value == nil || got.value.Value != "v2" {
		t.Fatalf("pair(pairMap, k2) = %+v, want v2", got)
	}

	if got := valueOf(&yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{{Value: "k"}, {Value: "v"}}}, "k"); got != nil {
		t.Fatalf("valueOf on SequenceNode = %+v, want nil", got)
	}
	if got := valueOf(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Value: "k"}}}, "k"); got != nil {
		t.Fatalf("valueOf on odd Content = %+v, want nil", got)
	}
	if got := valueOf(pairMap, "k2"); got == nil || got.Value != "v2" {
		t.Fatalf("valueOf(pairMap, k2) = %+v, want v2", got)
	}

	anchored, err := Open([]byte("---\nid: &a 01J8\n---\n"))
	if err != nil {
		t.Fatalf("open anchored: %v", err)
	}
	if err := anchored.Frontmatter().SetScalar("id", ""); !errors.Is(err, ErrAnchored) {
		t.Fatalf("SetScalar empty on anchored = %v, want ErrAnchored", err)
	}

	noFront, err := Open([]byte("# Body\n"))
	if err != nil {
		t.Fatalf("open noFront: %v", err)
	}
	if err := noFront.Frontmatter().SetScalar("missing", ""); err != nil {
		t.Fatalf("SetScalar empty on noFront: %v", err)
	}
	if got := string(noFront.Bytes()); got != "# Body\n" {
		t.Fatalf("noFront changed to %q", got)
	}

	oneByteRenderDoc := &Document{front: &yamlBlock{eol: "\n"}}
	if err := oneByteRenderDoc.front.appendKey(nil, []byte("\n")); err != nil || string(oneByteRenderDoc.front.open) != "---\n" {
		t.Fatalf("appendKey 1-byte = %v, open = %q", err, oneByteRenderDoc.front.open)
	}

	oneByteFrontDoc := &Document{front: &yamlBlock{open: []byte("---\n"), text: []byte("#"), closeDelimiter: []byte("---\n"), eol: "\n"}}
	if err := oneByteFrontDoc.Frontmatter().SetIdentifier("01J8"); err != nil {
		t.Fatalf("SetIdentifier on 1-byte comment front: %v", err)
	}
	if id, ok := oneByteFrontDoc.Frontmatter().GetIdentifier(); !ok || id != "01J8" {
		t.Fatalf("Identifier after 1-byte comment front = (%q, %v)", id, ok)
	}

	spacedOpenDoc := &Document{front: &yamlBlock{open: []byte("---\n"), closeDelimiter: []byte("---\n"), eol: "\r\n"}}
	if err := spacedOpenDoc.Frontmatter().SetIdentifier("01J8"); err != nil {
		t.Fatalf("SetIdentifier on spacedOpenDoc: %v", err)
	}
	if string(spacedOpenDoc.front.open) != "---\n" {
		t.Fatalf("spacedOpenDoc overwrote existing open delimiter: %q", spacedOpenDoc.front.open)
	}

	existingNoOpen := &Document{front: &yamlBlock{text: []byte("a: 1\n"), eol: "\n"}}
	existingNode, err := existingNoOpen.front.readMapping()
	if err != nil || existingNode == nil {
		t.Fatalf("readMapping: %v", err)
	}
	if err := existingNoOpen.front.appendKey(existingNode, []byte("b: 2\n")); err != nil {
		t.Fatalf("appendKey existingNode: %v", err)
	}
	if len(existingNoOpen.front.open) != 0 {
		t.Fatalf("existingNoOpen grew open delimiter %q", existingNoOpen.front.open)
	}

	indentDoc := &Document{front: &yamlBlock{text: []byte("  a: 1\n")}}
	if got := indentDoc.front.getNodeIndent(&yaml.Node{Kind: yaml.MappingNode}); got != "" {
		t.Fatalf("indent empty Content = %q, want empty", got)
	}
	if got := indentDoc.front.getNodeIndent(&yaml.Node{Content: []*yaml.Node{{Line: 1}}}); got != "  " {
		t.Fatalf("indent 1-item Content = %q, want 2 spaces", got)
	}
	if got := indentDoc.front.getNodeIndent(&yaml.Node{Content: []*yaml.Node{{Line: 0}}}); got != "" {
		t.Fatalf("indent Line 0 = %q, want empty", got)
	}
	if got := indentDoc.front.getNodeIndent(&yaml.Node{Content: []*yaml.Node{{Line: 2}}}); got != "" {
		t.Fatalf("indent Line==len(lines) = %q, want empty", got)
	}

	if got := string(addIndentToLines([]byte("x"), "  ")); got != "  x" {
		t.Fatalf("indentLines 1-byte = %q, want %q", got, "  x")
	}
	if got := string(addIndentToLines([]byte("\na\n \nb"), "  ")); got != "\n  a\n \n  b" {
		t.Fatalf("indentLines multi = %q, want %q", got, "\n  a\n \n  b")
	}
}

func TestSpanAndEndLineBoundaries(t *testing.T) {
	d := &Document{front: &yamlBlock{text: []byte("a: 1\nb: 2\n")}}
	if s, e, ok := d.front.findSpan(nil, "a"); s != 0 || e != 0 || ok {
		t.Fatalf("span(nil) = (%d, %d, %v)", s, e, ok)
	}
	if s, e, ok := d.front.findSpan(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Value: "a"}}}, "a"); s != 0 || e != 0 || ok {
		t.Fatalf("span(odd Content) = (%d, %d, %v)", s, e, ok)
	}
	if s, e, ok := d.front.findSpan(
		&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Value: "a", Line: 1, Column: 1}, {Value: "1", Line: 1}}},
		"missing",
	); s != 0 || e != 0 ||
		ok {
		t.Fatalf("span(missing) = (%d, %d, %v)", s, e, ok)
	}

	dupSpanNode := &yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{Value: "x", Line: 1, Column: 1},
			{Value: "k", Line: 1, Column: 4},
			{Value: "k", Line: 1, Column: 1},
			{Value: "1", Line: 1, Column: 4},
			{Value: "k", Line: 2, Column: 1},
			{Value: "2", Line: 2, Column: 4},
		},
	}
	if s, e, ok := d.front.findSpan(dupSpanNode, "k"); !ok || s != 0 || e != 5 {
		t.Fatalf("span(dupSpanNode, k) = (%d, %d, %v), want (0, 5, true)", s, e, ok)
	}

	if s, e, ok := d.front.findSpan(&yaml.Node{Content: []*yaml.Node{{Value: "a", Line: 0}, {Value: "1", Line: 1}}}, "a"); s != 0 || e != 0 || ok {
		t.Fatalf("span(keyLine 0) = (%d, %d, %v)", s, e, ok)
	}
	if s, e, ok := d.front.findSpan(&yaml.Node{Content: []*yaml.Node{{Value: "a", Line: 3}, {Value: "1", Line: 3}}}, "a"); s != 0 || e != 0 || ok {
		t.Fatalf("span(keyLine>=len(lines)) = (%d, %d, %v)", s, e, ok)
	}

	seqDoc, err := Open([]byte("---\ntags:\n- a\n- b\n---\n"))
	if err != nil {
		t.Fatalf("open seqDoc: %v", err)
	}
	seqMap, err := seqDoc.front.readMapping()
	if err != nil {
		t.Fatalf("readMapping seqDoc: %v", err)
	}
	if s, e, ok := seqDoc.front.findSpan(seqMap, "tags"); !ok || s != 0 || e != len(seqDoc.front.text) {
		t.Fatalf("span(seqDoc, tags) = (%d, %d, %v), want (0, %d, true)", s, e, ok, len(seqDoc.front.text))
	}

	zeroValNode := &yaml.Node{
		Content: []*yaml.Node{
			{Value: "a", Line: 1, Column: 1},
			{Kind: yaml.ScalarNode, Line: 0},
		},
	}
	if s, e, ok := d.front.findSpan(zeroValNode, "a"); !ok || s != 0 || e != 5 {
		t.Fatalf("span(zeroValNode) = (%d, %d, %v), want (0, 5, true)", s, e, ok)
	}

	clampNextNode := &yaml.Node{
		Content: []*yaml.Node{
			{Value: "a", Line: 1, Column: 1},
			{Kind: yaml.MappingNode, Line: 5},
			{Value: "b", Line: 2, Column: 1},
			{Kind: yaml.ScalarNode, Line: 2},
		},
	}
	if s, e, ok := d.front.findSpan(clampNextNode, "a"); !ok || s != 0 || e != 5 {
		t.Fatalf("span(clampNextNode) = (%d, %d, %v), want (0, 5, true)", s, e, ok)
	}

	withCommentDoc := &Document{front: &yamlBlock{text: []byte("a: 1\n# comment\nb: 2\n")}}
	withCommentNode := &yaml.Node{
		Content: []*yaml.Node{
			{Value: "a", Line: 1, Column: 1},
			{Kind: yaml.ScalarNode, Line: 1, Column: 4},
			{Value: "b", Line: 3, Column: 1},
			{Kind: yaml.ScalarNode, Line: 3, Column: 4},
		},
	}
	if s, e, ok := withCommentDoc.front.findSpan(withCommentNode, "a"); !ok || s != 0 || e != 5 {
		t.Fatalf("span(withCommentNode) = (%d, %d, %v), want (0, 5, true)", s, e, ok)
	}

	clampLinesNode := &yaml.Node{
		Content: []*yaml.Node{
			{Value: "a", Line: 1, Column: 1},
			{Kind: yaml.MappingNode, Line: 10},
		},
	}
	if s, e, ok := d.front.findSpan(clampLinesNode, "a"); !ok || s != 0 || e != 10 {
		t.Fatalf("span(clampLinesNode) = (%d, %d, %v), want (0, 10, true)", s, e, ok)
	}

	lines := getLineOffsets(d.front.text)
	if got := d.front.endLine(lines, nil, 1); got != 0 {
		t.Fatalf("endLine(nil) = %d, want 0", got)
	}
	if got := d.front.endLine(lines, &yaml.Node{Line: 0}, 1); got != 0 {
		t.Fatalf("endLine(Line 0) = %d, want 0", got)
	}

	oddMap := &yaml.Node{
		Kind: yaml.MappingNode,
		Line: 1,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Line: 1, Column: 1},
		},
	}
	if got := d.front.endLineOfMapping(lines, oddMap); got != 1 {
		t.Fatalf("endLineOfMapping(oddMap) = %d, want 1", got)
	}
	evenMap := &yaml.Node{
		Kind: yaml.MappingNode,
		Line: 1,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Line: 1, Column: 1},
			{Kind: yaml.MappingNode, Line: 4},
			{Kind: yaml.ScalarNode, Line: 2, Column: 1},
			{Kind: yaml.MappingNode, Line: 3},
		},
	}
	if got := d.front.endLineOfMapping(lines, evenMap); got != 4 {
		t.Fatalf("endLineOfMapping(evenMap) = %d, want 4", got)
	}

	scalarDoc := &Document{front: &yamlBlock{text: []byte("a: |\n  x\n\n b\nc: 2\n  d: 3\n")}}
	scalarLines := getLineOffsets(scalarDoc.front.text)
	if got := scalarDoc.front.endLineOfScalar(scalarLines, &yaml.Node{Kind: yaml.ScalarNode, Line: 1}, 1); got != 4 {
		t.Fatalf("endLineOfScalar = %d, want 4", got)
	}
	twoLineDoc := &Document{front: &yamlBlock{text: []byte("a: |\n  x\n")}}
	twoLines := getLineOffsets(twoLineDoc.front.text)
	if got := twoLineDoc.front.endLineOfScalar(twoLines, &yaml.Node{Kind: yaml.ScalarNode, Line: 1}, 1); got != 2 {
		t.Fatalf("endLineOfScalar(twoLineDoc) = %d, want 2", got)
	}
}

func TestReadMappingAndNodePredicates(t *testing.T) {
	d := &Document{front: &yamlBlock{text: []byte("a: 1\n")}}
	n1, err := d.front.readMapping()
	if err != nil || n1 == nil {
		t.Fatalf("readMapping 1: %v", err)
	}
	n2, err := d.front.readMapping()
	if err != nil || n1 != n2 {
		t.Fatalf("readMapping did not return cached pointer: %p vs %p", n1, n2)
	}

	oneCharInvalid := &Document{front: &yamlBlock{text: []byte("[")}}
	if _, err := oneCharInvalid.front.readMapping(); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("readMapping([) = %v, want ErrUnreadable", err)
	}

	notMapping := &Document{front: &yamlBlock{text: []byte("- item\n")}}
	if _, err := notMapping.front.readMapping(); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("readMapping(- item) = %v, want ErrUnreadable", err)
	}

	badWritable := &Document{front: &yamlBlock{text: []byte(": bad")}}
	if n, err := badWritable.front.getWritableNode(); n != nil || !errors.Is(err, ErrUnreadable) {
		t.Fatalf("getWritableNode(bad) = (%v, %v), want (nil, ErrUnreadable)", n, err)
	}

	if hasAnchor(nil) {
		t.Fatal("hasAnchor(nil) = true")
	}
	if !hasAnchor(&yaml.Node{Kind: yaml.ScalarNode, Anchor: "a"}) {
		t.Fatal("hasAnchor(Anchor) = false")
	}
	if !hasAnchor(&yaml.Node{Kind: yaml.AliasNode}) {
		t.Fatal("hasAnchor(AliasNode) = false")
	}

	if isFlowCollection(nil) {
		t.Fatal("isFlowCollection(nil) = true")
	}
	if isFlowCollection(&yaml.Node{Kind: yaml.ScalarNode, Style: yaml.FlowStyle}) {
		t.Fatal("isFlowCollection(ScalarNode) = true")
	}
	if !isFlowCollection(&yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}) {
		t.Fatal("isFlowCollection(Flow SequenceNode) = false")
	}

	if isNullValue(&yaml.Node{Kind: yaml.MappingNode, Tag: "!!null", Value: ""}) {
		t.Fatal("isNullValue(MappingNode) = true")
	}
	if isNullValue(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: ""}) {
		t.Fatal("isNullValue(!!str) = true")
	}

	flowChildTree := &yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.MappingNode},
			{Kind: yaml.MappingNode, Style: yaml.FlowStyle},
		},
	}
	if !hasFlowStyle(flowChildTree) {
		t.Fatal("hasFlowStyle(flowChildTree) = false")
	}
}

func TestKeysMethodsAndBoundaries(t *testing.T) {
	emptyDoc := &Document{front: &yamlBlock{}}
	if id, ok := emptyDoc.Frontmatter().GetIdentifier(); id != "" || ok {
		t.Fatalf("emptyDoc.Identifier() = (%q, %v)", id, ok)
	}
	if title, ok := emptyDoc.Frontmatter().GetTitle(); title != "" || ok {
		t.Fatalf("emptyDoc.Title() = (%q, %v)", title, ok)
	}
	if list, ok := emptyDoc.Frontmatter().List("tags"); list != nil || ok {
		t.Fatalf("emptyDoc.Frontmatter().List() = (%v, %v)", list, ok)
	}

	badDoc := &Document{front: &yamlBlock{text: []byte(": bad")}}
	if id, ok := badDoc.Frontmatter().GetIdentifier(); id != "" || ok {
		t.Fatalf("badDoc.Identifier() = (%q, %v)", id, ok)
	}
	if title, ok := badDoc.Frontmatter().GetTitle(); title != "" || ok {
		t.Fatalf("badDoc.Title() = (%q, %v)", title, ok)
	}
	if list, ok := badDoc.Frontmatter().List("tags"); list != nil || ok {
		t.Fatalf("badDoc.Frontmatter().List() = (%v, %v)", list, ok)
	}
	if names, ok := badDoc.Frontmatter().ListEntryNames("load"); names != nil || ok {
		t.Fatalf("badDoc.EntryNames() = (%v, %v)", names, ok)
	}

	oddMappingDoc := &Document{front: &yamlBlock{
		mapping: &yaml.Node{
			Kind:    yaml.MappingNode,
			Content: []*yaml.Node{{Kind: yaml.ScalarNode, Value: "id"}},
		},
	}}
	if id, ok := oddMappingDoc.Frontmatter().GetIdentifier(); id != "" || ok {
		t.Fatalf("oddMappingDoc.Identifier() = (%q, %v)", id, ok)
	}
	if title, ok := oddMappingDoc.Frontmatter().GetTitle(); title != "" || ok {
		t.Fatalf("oddMappingDoc.Title() = (%q, %v)", title, ok)
	}

	valCollisionDoc, err := Open([]byte("---\nother: id\nid: real-id\nother2: title\ntitle: real-title\n---\n"))
	if err != nil {
		t.Fatalf("Open valCollisionDoc: %v", err)
	}
	if id, ok := valCollisionDoc.Frontmatter().GetIdentifier(); !ok || id != "real-id" {
		t.Fatalf("valCollisionDoc.Identifier() = (%q, %v), want real-id", id, ok)
	}
	if title, ok := valCollisionDoc.Frontmatter().GetTitle(); !ok || title != "real-title" {
		t.Fatalf("valCollisionDoc.Title() = (%q, %v), want real-title", title, ok)
	}

	blankTitleDoc, err := Open([]byte("---\ntitle: \"   \"\n---\n"))
	if err != nil {
		t.Fatalf("Open blankTitleDoc: %v", err)
	}
	if title, ok := blankTitleDoc.Frontmatter().GetTitle(); title != "" || ok {
		t.Fatalf("blankTitleDoc.Title() = (%q, %v), want empty/false", title, ok)
	}

	mixedListDoc := &Document{front: &yamlBlock{
		mapping: &yaml.Node{
			Kind: yaml.MappingNode,
			Content: []*yaml.Node{
				{Kind: yaml.ScalarNode, Value: "tags"},
				{
					Kind: yaml.SequenceNode,
					Content: []*yaml.Node{
						{Kind: yaml.MappingNode, Tag: "!!str", Value: "skip"},
						{Kind: yaml.ScalarNode, Tag: "!!str", Value: "keep"},
					},
				},
			},
		},
	}}
	if list, ok := mixedListDoc.Frontmatter().List("tags"); !ok || !reflect.DeepEqual(list, []string{"keep"}) {
		t.Fatalf("mixedListDoc.Frontmatter().List() = (%v, %v), want [keep]", list, ok)
	}

	if got := emptyDoc.Frontmatter().findEntries(nil, "load"); got == nil || got.Kind != yaml.MappingNode {
		t.Fatalf("entries(nil) = %+v, want MappingNode", got)
	}
	nullEntryDoc, err := Open([]byte("---\nload:\nscalar: 1\n---\n"))
	if err != nil {
		t.Fatalf("Open nullEntryDoc: %v", err)
	}
	if names, ok := nullEntryDoc.Frontmatter().ListEntryNames("load"); !ok || len(names) != 0 {
		t.Fatalf("EntryNames(null load) = (%v, %v), want empty/true", names, ok)
	}
	if names, ok := nullEntryDoc.Frontmatter().ListEntryNames("missing"); !ok || len(names) != 0 {
		t.Fatalf("EntryNames(missing) = (%v, %v), want empty/true", names, ok)
	}
	if names, ok := nullEntryDoc.Frontmatter().ListEntryNames("scalar"); ok || names != nil {
		t.Fatalf("EntryNames(scalar) = (%v, %v), want nil/false", names, ok)
	}

	badUnterminated := &Document{front: &yamlBlock{isUnterminated: true, text: []byte(": bad")}}
	if err := badUnterminated.Frontmatter().SetMapping("load", []Entry{{Key: "a", Value: 1}}); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("SetMapping on badUnterminated = %v, want ErrUnreadable", err)
	}
	if err := nullEntryDoc.Frontmatter().SetMapping("load", []Entry{{Key: "a", Value: failingYAMLMarshaler{}}}); err == nil {
		t.Fatal("SetMapping with failingYAMLMarshaler succeeded, want error")
	}
	if err := nullEntryDoc.Frontmatter().SetValue("load", failingYAMLMarshaler{}); err == nil {
		t.Fatal("SetValue with failingYAMLMarshaler succeeded, want error")
	}

	verbatimDoc, err := Open([]byte("---\nid: 01J8\nload:\n  sat: 50\n---\n"))
	if err != nil {
		t.Fatalf("Open verbatimDoc: %v", err)
	}
	if err := verbatimDoc.Frontmatter().SetMapping("load", []Entry{{Key: "missing", IsVerbatim: true}, {Key: "sat", IsVerbatim: true}}); err != nil {
		t.Fatalf("SetMapping partial verbatim: %v", err)
	}
	if names, ok := verbatimDoc.Frontmatter().ListEntryNames("load"); !ok || !reflect.DeepEqual(names, []string{"sat"}) {
		t.Fatalf("EntryNames after partial verbatim = (%v, %v)", names, ok)
	}
	if err := verbatimDoc.Frontmatter().SetMapping("load", []Entry{{Key: "missing", IsVerbatim: true}}); err != nil {
		t.Fatalf("SetMapping all missing verbatim: %v", err)
	}
	if strings.Contains(string(verbatimDoc.Bytes()), "load:") {
		t.Fatalf("all-missing verbatim did not remove key:\n%s", verbatimDoc.Bytes())
	}

	if got := emptyDoc.Frontmatter().getSpelling("tags"); got == nil || len(got) != 0 {
		t.Fatalf("emptyDoc.getSpelling = %v, want non-nil empty map", got)
	}
	if got := badDoc.Frontmatter().getSpelling("tags"); got == nil || len(got) != 0 {
		t.Fatalf("badDoc.getSpelling = %v, want non-nil empty map", got)
	}
	if got := nullEntryDoc.Frontmatter().getSpelling("scalar"); got == nil || len(got) != 0 {
		t.Fatalf("nullEntryDoc.Frontmatter().getSpelling(scalar) = %v, want non-nil empty map", got)
	}
}
