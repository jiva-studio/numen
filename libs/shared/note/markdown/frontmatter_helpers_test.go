package markdown

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestLinkblockHelpersAndBoundaries(t *testing.T) {
	anchored, err := Open([]byte("---\nid: &a 01J8\n---\n"))
	if err != nil {
		t.Fatalf("Open anchored: %v", err)
	}
	if _, err := anchored.Links().block(); !errors.Is(err, ErrAnchored) {
		t.Fatalf("anchored.Links().block() = %v, want ErrAnchored", err)
	}
	if err := anchored.Links().Set(domain.Link{Target: domain.ParseAddress("A"), Role: domain.RoleJump}); !errors.Is(err, ErrAnchored) {
		t.Fatalf("anchored.Links().Set() = %v, want ErrAnchored", err)
	}
	if _, err := anchored.Links().Remove(domain.LinkKey{Target: domain.ParseAddress("A")}); !errors.Is(err, ErrAnchored) {
		t.Fatalf("anchored.Links().Remove() = %v, want ErrAnchored", err)
	}
	if err := anchored.Links().SetOfType("preset", domain.ParseAddress("A"), domain.RoleRef); !errors.Is(err, ErrAnchored) {
		t.Fatalf("anchored.Links().SetOfType() = %v, want ErrAnchored", err)
	}
	if _, err := anchored.Links().Update(domain.ParseAddress("A"), domain.Link{Role: domain.RoleJump}); !errors.Is(err, ErrAnchored) {
		t.Fatalf("anchored.Links().Update() = %v, want ErrAnchored", err)
	}
	if _, err := anchored.Links().Redirect(domain.ParseAddress("A"), "B"); !errors.Is(err, ErrAnchored) {
		t.Fatalf("anchored.Links().Redirect() = %v, want ErrAnchored", err)
	}

	noLinksDoc, err := Open([]byte("---\nid: 01J8\n---\n"))
	if err != nil {
		t.Fatalf("Open noLinksDoc: %v", err)
	}
	b, err := noLinksDoc.Links().block()
	if err != nil || b.isFound || b.indent != "  " {
		t.Fatalf("noLinksDoc.Links().block() = (%+v, %v)", b, err)
	}

	nullLinksDoc, err := Open([]byte("---\nlinks:\n---\n"))
	if err != nil {
		t.Fatalf("Open nullLinksDoc: %v", err)
	}
	b, err = nullLinksDoc.Links().block()
	if err != nil || !b.isFound || b.indent != "  " {
		t.Fatalf("nullLinksDoc.Links().block() = (%+v, %v)", b, err)
	}
	if n, err := nullLinksDoc.Links().Remove(
		domain.LinkKey{Target: domain.ParseAddress("A")},
	); err != nil || n != 0 ||
		!strings.Contains(string(nullLinksDoc.Bytes()), "links:") {
		t.Fatalf("nullLinksDoc.RemoveLink = (%d, %v), bytes = %q", n, err, nullLinksDoc.Bytes())
	}
	if err := nullLinksDoc.Links().SetOfType("preset", domain.Address{}, domain.RoleRef); err != nil || !strings.Contains(string(nullLinksDoc.Bytes()), "links:") {
		t.Fatalf("nullLinksDoc.SetLinkOfType empty = %v, bytes = %q", err, nullLinksDoc.Bytes())
	}

	nilItemsDoc := &Document{front: &yamlBlock{
		text: []byte("links:\n"),
		mapping: &yaml.Node{
			Kind: yaml.MappingNode,
			Content: []*yaml.Node{
				{Kind: yaml.ScalarNode, Value: "links", Line: 1, Column: 1},
				nil,
			},
		},
	}}
	if b, err := nilItemsDoc.Links().block(); err != nil || !b.isFound || b.indent != "  " {
		t.Fatalf("nilItemsDoc.Links().block() = (%+v, %v)", b, err)
	}

	emptySeqDoc := &Document{front: &yamlBlock{
		text: []byte("links:\n"),
		mapping: &yaml.Node{
			Kind: yaml.MappingNode,
			Content: []*yaml.Node{
				{Kind: yaml.ScalarNode, Value: "links", Line: 1, Column: 1},
				{Kind: yaml.SequenceNode, Line: 1, Column: 1},
			},
		},
	}}
	if b, err := emptySeqDoc.Links().block(); err != nil || b.indent != "  " {
		t.Fatalf("emptySeqDoc.Links().block() = (%+v, %v)", b, err)
	}

	entriesDoc := &Document{front: &yamlBlock{text: []byte("  - to: A\n    role: jump\n  - to: B\n    role: parent\n")}}
	seqItems := &yaml.Node{
		Kind:   yaml.SequenceNode,
		Column: 3,
		Content: []*yaml.Node{
			{
				Kind: yaml.MappingNode,
				Line: 1,
				Content: []*yaml.Node{
					{Kind: yaml.ScalarNode, Value: "to", Line: 1, Column: 5},
					{Kind: yaml.ScalarNode, Value: "A", Line: 4, Column: 9},
				},
			},
			{
				Kind: yaml.MappingNode,
				Line: 3,
				Content: []*yaml.Node{
					{Kind: yaml.ScalarNode, Value: "to", Line: 3, Column: 5},
					{Kind: yaml.ScalarNode, Value: "B", Line: 1, Column: 9},
				},
			},
			{Kind: yaml.MappingNode, Line: 0},
			{Kind: yaml.MappingNode, Line: 6},
		},
	}
	gotEntries, gotIndent := entriesDoc.Links().readBlockEntries(seqItems, 25)
	if len(gotEntries) != 2 || gotIndent != "  " {
		t.Fatalf("readBlockEntries = (%d, %q), want (2, \"  \")", len(gotEntries), gotIndent)
	}
	if gotEntries[0].start != 0 || gotEntries[0].end != 25 {
		t.Fatalf("gotEntries[0] span = (%d, %d), want (0, 25)", gotEntries[0].start, gotEntries[0].end)
	}
	if gotEntries[1].start != 25 || gotEntries[1].end != 35 {
		t.Fatalf("gotEntries[1] span = (%d, %d), want (25, 35)", gotEntries[1].start, gotEntries[1].end)
	}

	addDoc, err := Open(
		[]byte(
			"---\nlinks:\n  - to: A\n    role: ref\n    type: other\n  - to: A # keep comment\n    role: parent\n    type: target\n    note: initial\n---\n",
		),
	)
	if err != nil {
		t.Fatalf("Open addDoc: %v", err)
	}
	if err := addDoc.Links().Add(domain.Link{
		Target: domain.ParseAddress("A"),
		Role:   domain.RoleParent,
		Type:   "target",
	}); err != nil {
		t.Fatalf("AddLink unchanged: %v", err)
	}
	if !strings.Contains(string(addDoc.Bytes()), "# keep comment") {
		t.Fatalf("AddLink unchanged rewrote entry:\n%s", addDoc.Bytes())
	}
	if err := addDoc.Links().Add(domain.Link{
		Target: domain.ParseAddress("A"),
		Role:   domain.RoleChild,
		Type:   "target",
		Marker: domain.MarkerArrow,
		Note:   "updated",
	}); err != nil {
		t.Fatalf("AddLink updated: %v", err)
	}
	gotAdd := string(addDoc.Bytes())
	if !strings.Contains(gotAdd, "marker: arrow") || !strings.Contains(gotAdd, "note: updated") || !strings.Contains(gotAdd, "type: other") {
		t.Fatalf("AddLink updated output:\n%s", gotAdd)
	}

	setLinkDoc, err := Open([]byte("---\nlinks:\n  - to: Other\n    role: jump\n  - to: OldA\n    role: parent\n  - to: NewA\n    role: child\n---\n"))
	if err != nil {
		t.Fatalf("Open setLinkDoc: %v", err)
	}
	if err := setLinkDoc.Links().Set(
		domain.Link{Target: domain.ParseAddress("NewA"), Role: domain.RoleRef},
		domain.ParseAddress("OldA"),
	); err != nil {
		t.Fatalf("SetLink: %v", err)
	}
	gotSetLink := string(setLinkDoc.Bytes())
	if !strings.Contains(gotSetLink, "to: OldA\n    role: ref") || strings.Contains(gotSetLink, "to: NewA") {
		t.Fatalf("SetLink did not deduplicate to first matching target:\n%s", gotSetLink)
	}

	unownedSetDoc, err := Open([]byte("---\nlinks:\n  - to: A\n    role: parent\n    custom: 1\n---\n"))
	if err != nil {
		t.Fatalf("Open unownedSetDoc: %v", err)
	}
	if err := unownedSetDoc.Links().Set(domain.Link{Target: domain.ParseAddress("A"), Role: domain.RoleRef}); !errors.Is(err, ErrNotOwned) {
		t.Fatalf("SetLink on unowned = %v, want ErrNotOwned", err)
	}

	removeRoleDoc, err := Open([]byte("---\nlinks:\n  - to: A\n    role: parent\n  - to: B\n    role: child\n  - to: A\n    role: child\n---\n"))
	if err != nil {
		t.Fatalf("Open removeRoleDoc: %v", err)
	}
	removedCount, err := removeRoleDoc.Links().Remove(domain.LinkKey{Target: domain.ParseAddress("A"), Role: domain.RoleChild})
	if err != nil || removedCount != 1 {
		t.Fatalf("RemoveLink by role = (%d, %v), want 1", removedCount, err)
	}
	if !strings.Contains(string(removeRoleDoc.Bytes()), "role: parent") || !strings.Contains(string(removeRoleDoc.Bytes()), "to: B") {
		t.Fatalf("RemoveLink removed wrong entry:\n%s", removeRoleDoc.Bytes())
	}

	carrying, remCount, err := findTypedEntries([]entry{
		{link: domain.Link{Type: "other"}, isReadable: true, isOwned: true},
		{link: domain.Link{Type: "preset"}, isReadable: true, isOwned: true},
	}, "preset")
	if err != nil || !reflect.DeepEqual(carrying, []int{1}) || remCount != 1 {
		t.Fatalf("findTypedEntries = (%v, %d, %v), want ([1], 1, nil)", carrying, remCount, err)
	}

	multiPresetDoc, err := Open([]byte("---\nlinks:\n  - to: P1\n    role: ref\n    type: preset\n  - to: P2\n    role: ref\n    type: preset\n---\n"))
	if err != nil {
		t.Fatalf("Open multiPresetDoc: %v", err)
	}
	if err := multiPresetDoc.Links().SetOfType("preset", domain.ParseAddress("P3"), domain.RoleRef); err != nil {
		t.Fatalf("SetLinkOfType multiPresetDoc: %v", err)
	}
	if strings.Count(string(multiPresetDoc.Bytes()), "type: preset") != 1 || !strings.Contains(string(multiPresetDoc.Bytes()), "to: P3") {
		t.Fatalf("SetLinkOfType did not collapse multiple entries:\n%s", multiPresetDoc.Bytes())
	}

	origLink := domain.Link{
		Target: domain.ParseAddress("A"),
		Role:   domain.RoleParent,
		Type:   "t1",
		Note:   "w1",
		Label:  "l1",
		Marker: domain.MarkerArrow,
	}
	if got := applyLinkChange(origLink, domain.Link{}); got != origLink {
		t.Fatalf("applyLinkChange empty = %+v, want %+v", got, origLink)
	}
	changedLink := domain.Link{
		Role:   domain.RoleChild,
		Type:   "t2",
		Note:   "w2",
		Label:  "l2",
		Marker: domain.LinkMarker("custom"),
	}
	if got := applyLinkChange(
		origLink,
		changedLink,
	); got.Role != domain.RoleChild || got.Type != "t2" || got.Note != "w2" || got.Label != "l2" ||
		got.Marker != domain.LinkMarker("custom") {
		t.Fatalf("applyLinkChange full = %+v", got)
	}

	updateOrderDoc, err := Open([]byte("---\nlinks:\n  - to: Target\n    role: parent\n  - to: Other\n    role: jump\n---\n"))
	if err != nil {
		t.Fatalf("Open updateOrderDoc: %v", err)
	}
	if n, err := updateOrderDoc.Links().Update(domain.ParseAddress("Target"), domain.Link{Role: domain.RoleChild}); err != nil || n != 1 {
		t.Fatalf("UpdateLink = (%d, %v), want 1", n, err)
	}

	redirectOrderDoc, err := Open(
		[]byte(
			"---\nlinks:\n  - to: Target\n    role: parent\n  - to: Other\n    role: jump\n  - to: Target\n    role: unknown_role\n  - to: Target\n    role: parent\n    extra: 1\n---\n",
		),
	)
	if err != nil {
		t.Fatalf("Open redirectOrderDoc: %v", err)
	}
	if moved, err := redirectOrderDoc.Links().Redirect(domain.ParseAddress("Target"), "Moved"); err != nil || moved != 1 {
		t.Fatalf("RedirectLinks = (%d, %v), want 1", moved, err)
	}

	if got := linkOf(&yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{Value: "label"},
			{Value: "to"},
			{Value: "to"},
			{Value: "Dest"},
			{Value: "orphan"},
		},
	}); got.Label != "to" || got.Target.Value != "Dest" {
		t.Fatalf("linkOf = %+v", got)
	}

	if isReadable(&yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{Value: "role"},
			{Value: "parent"},
		},
	}) {
		t.Fatal("isReadable without target = true")
	}

	if hasOnlyOwnedKeys(&yaml.Node{Kind: yaml.ScalarNode}) {
		t.Fatal("hasOnlyOwnedKeys(ScalarNode) = true")
	}
	if !hasOnlyOwnedKeys(&yaml.Node{
		Kind:    yaml.MappingNode,
		Content: []*yaml.Node{{Value: "to"}},
	}) {
		t.Fatal("hasOnlyOwnedKeys(odd Content) = false")
	}

	if got := keepLinkNotation("[[a", "B"); got != "B" {
		t.Fatalf("keepLinkNotation([[a) = %q, want B", got)
	}
	if got := keepLinkNotation("a]]", "B"); got != "B" {
		t.Fatalf("keepLinkNotation(a]]) = %q, want B", got)
	}
	if got := keepLinkNotation("Old]]", "B"); got != "B" {
		t.Fatalf("keepLinkNotation(Old]]) = %q, want B", got)
	}
	if got := keepLinkNotation("[[Old", "B"); got != "B" {
		t.Fatalf("keepLinkNotation([[Old) = %q, want B", got)
	}
	if got := keepLinkNotation("[[]]", "B"); got != "[[B]]" {
		t.Fatalf("keepLinkNotation([[]]) = %q, want [[B]]", got)
	}
	if got := keepLinkNotation("[[old|alias]]", "B"); got != "[[B|alias]]" {
		t.Fatalf("keepLinkNotation([[old|alias]]) = %q, want [[B|alias]]", got)
	}
}

func TestScalarHelpersAndBoundaries(t *testing.T) {
	d := &Document{front: &yamlBlock{text: []byte("\"actual\"\n")}}
	if s, e, ok := d.front.findScalarSpan(&yaml.Node{Kind: yaml.MappingNode}); s != 0 || e != 0 || ok {
		t.Fatalf("scalarSpan(MappingNode) = (%d, %d, %v)", s, e, ok)
	}
	if s, e, ok := d.front.findScalarSpan(&yaml.Node{Kind: yaml.ScalarNode, Style: yaml.LiteralStyle, Line: 1, Column: 1}); s != 0 || e != 0 || ok {
		t.Fatalf("scalarSpan(LiteralStyle) = (%d, %d, %v)", s, e, ok)
	}
	if s, e, ok := d.front.findScalarSpan(
		&yaml.Node{Kind: yaml.ScalarNode, Style: yaml.DoubleQuotedStyle, Line: 1, Column: 1, Value: "mismatch"},
	); s != 0 || e != 0 ||
		ok {
		t.Fatalf("scalarSpan(mismatch) = (%d, %d, %v)", s, e, ok)
	}

	if pos, ok := d.front.readScalarStart(&yaml.Node{Kind: yaml.SequenceNode}); pos != 0 || ok {
		t.Fatalf("readScalarStart(SequenceNode) = (%d, %v)", pos, ok)
	}
	if pos, ok := d.front.readScalarStart(&yaml.Node{Kind: yaml.ScalarNode, Line: 0, Column: 1}); pos != 0 || ok {
		t.Fatalf("readScalarStart(Line 0) = (%d, %v)", pos, ok)
	}
	if pos, ok := d.front.readScalarStart(&yaml.Node{Kind: yaml.ScalarNode, Line: 2, Column: 1}); pos != 0 || ok {
		t.Fatalf("readScalarStart(Line>=len) = (%d, %v)", pos, ok)
	}
	if pos, ok := d.front.readScalarStart(&yaml.Node{Kind: yaml.ScalarNode, Line: 1, Column: 0}); pos != 0 || ok {
		t.Fatalf("readScalarStart(Column 0) = (%d, %v)", pos, ok)
	}
	if pos, ok := d.front.readScalarStart(&yaml.Node{Kind: yaml.ScalarNode, Line: 1, Column: 1}); !ok || pos != 0 {
		t.Fatalf("readScalarStart(1, 1) = (%d, %v), want (0, true)", pos, ok)
	}

	noBreakDoc := &Document{front: &yamlBlock{text: []byte("abc")}}
	if pos, ok := noBreakDoc.front.readScalarStart(&yaml.Node{Kind: yaml.ScalarNode, Line: 1, Column: 10}); pos != 0 || ok {
		t.Fatalf("readScalarStart(past end) = (%d, %v), want (0, false)", pos, ok)
	}

	if end, ok := noBreakDoc.front.findScalarEnd(&yaml.Node{Style: 0, Value: "abcd"}, 0); end != 0 || ok {
		t.Fatalf("findScalarEnd(past end) = (%d, %v)", end, ok)
	}
	if end, ok := noBreakDoc.front.findScalarEnd(&yaml.Node{Style: 0, Value: "abc"}, 0); !ok || end != 3 {
		t.Fatalf("findScalarEnd(exact end) = (%d, %v), want (3, true)", end, ok)
	}
	if end, ok := noBreakDoc.front.findScalarEnd(&yaml.Node{Style: 0, Value: "abd"}, 0); end != 0 || ok {
		t.Fatalf("findScalarEnd(mismatch) = (%d, %v)", end, ok)
	}
	if end, ok := d.front.findScalarEnd(&yaml.Node{Style: yaml.TaggedStyle, Value: "actual"}, 0); end != 0 || ok {
		t.Fatalf("findScalarEnd(TaggedStyle) = (%d, %v), want (0, false)", end, ok)
	}

	if isValidScalarSpan([]byte("[unclosed"), 0, 9, "") {
		t.Fatal("isValidScalarSpan(invalid YAML, empty want) = true")
	}
	if isValidScalarSpan([]byte("actual"), 0, 6, "want") {
		t.Fatal("isValidScalarSpan(mismatch) = true")
	}

	if canEscapeBackslash([]byte(`'\a'`), 1, '\'') {
		t.Fatal("canEscapeBackslash(single quote) = true")
	}
	if canEscapeBackslash([]byte(`"\`), 1, '"') {
		t.Fatal("canEscapeBackslash(at end) = true")
	}
	if !canEscapeBackslash([]byte(`"\"`), 1, '"') {
		t.Fatal("canEscapeBackslash(valid) = false")
	}
	if canEscapeBackslash([]byte("\"\\\n\""), 1, '"') {
		t.Fatal("canEscapeBackslash(before newline) = true")
	}

	if isEscapedSingleQuote([]byte(`"''"`), 1, '"') {
		t.Fatal("isEscapedSingleQuote(double quote) = true")
	}
	if isEscapedSingleQuote([]byte(`'a'`), 2, '\'') {
		t.Fatal("isEscapedSingleQuote(at end) = true")
	}
	if !isEscapedSingleQuote([]byte(`'''`), 1, '\'') {
		t.Fatal("isEscapedSingleQuote(valid) = false")
	}

	if end, ok := findQuotedEnd([]byte("abc"), 0, '"'); end != 0 || ok {
		t.Fatalf("findQuotedEnd(unquoted) = (%d, %v)", end, ok)
	}
	if end, ok := findQuotedEnd([]byte(`""`), 0, '"'); !ok || end != 2 {
		t.Fatalf("findQuotedEnd(empty quotes) = (%d, %v), want (2, true)", end, ok)
	}
	if end, ok := findQuotedEnd([]byte("\"a\nb\""), 0, '"'); end != 0 || ok {
		t.Fatalf("findQuotedEnd(multiline) = (%d, %v)", end, ok)
	}

	if got, err := encodeScalarLike("true", 0); err != nil || got != `"true"` {
		t.Fatalf("scalarLike(true, 0) = (%q, %v), want \"true\"", got, err)
	}
	if got, err := encodeScalarLike("true", yaml.TaggedStyle); err != nil || got != "true" {
		t.Fatalf("scalarLike(true, TaggedStyle) = (%q, %v), want true", got, err)
	}
	if got, err := encodeScalarLike("null", yaml.TaggedStyle); err != nil || got != `"null"` {
		t.Fatalf("scalarLike(null, TaggedStyle) = (%q, %v), want \"null\"", got, err)
	}
	if got, err := encodeScalarLike("a\r\nb", yaml.SingleQuotedStyle); err != nil || got != `"a\r\nb"` {
		t.Fatalf("scalarLike(CRLF, SingleQuotedStyle) = (%q, %v), want \"a\\r\\nb\"", got, err)
	}
}

func TestSetListReplacesAMultiLineFlowSequence(t *testing.T) {
	d, err := Open([]byte("---\ntags: [port,\n  sea\n  ]\ntitle: T\n---\nbody\n"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	if err := d.Frontmatter().SetList("tags", []string{"wharf"}); err != nil {
		t.Fatalf("SetList: %v: the span of tags ends before the closing bracket", err)
	}

	got := Parse(domain.FileStat{Path: "a.md"}, d.Bytes())
	if got.FrontmatterErr != "" {
		t.Fatalf("the note stopped being readable: %s\n%s", got.FrontmatterErr, d.Bytes())
	}
	if !reflect.DeepEqual(got.Frontmatter["tags"], []any{"wharf"}) || got.Frontmatter["title"] != "T" {
		t.Errorf("frontmatter = %v, want tags [wharf] and title T\n%s", got.Frontmatter, d.Bytes())
	}
}
