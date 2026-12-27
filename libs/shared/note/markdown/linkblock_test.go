package markdown

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Everything under `links:` but a block sequence fails: an entry is
// replaced on its own, and nothing else there is laid out a line at a time.
func TestLinksThatAreNotABlockSequenceAreRefused(t *testing.T) {
	for name, raw := range map[string]string{
		"a flow mapping":  "---\nid: 01\nlinks: {}\ntype: sample\n---\nbody\n",
		"a filled one":    "---\nid: 01\nlinks: {a: b}\ntype: sample\n---\nbody\n",
		"a flow sequence": "---\nid: 01\nlinks: [{to: A, role: jump}]\n---\nbody\n",
		"a scalar":        "---\nid: 01\nlinks: none\n---\nbody\n",
		"a written null":  "---\nid: 01\nlinks: ~\ntype: sample\n---\nbody\n",
		"the word null":   "---\nid: 01\nlinks: null\ntype: sample\n---\nbody\n",
	} {
		t.Run(name, func(t *testing.T) {
			d, err := Open([]byte(raw))
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			err = d.Links().Add(domain.Link{Target: domain.ParseAddress("P"), Role: domain.RoleRef, Type: "preset"})
			if !errors.Is(err, ErrInline) {
				t.Errorf("want ErrInline, got %v", err)
			}
			if got := string(d.Bytes()); got != raw {
				t.Errorf("a failed write changed the note\n want %q\n  got %q", raw, got)
			}
		})
	}
}

// A `links:` key holding nothing is where a first entry is written.
func TestAnEmptyLinksKeyConsumesTheFirstEntry(t *testing.T) {
	d, err := Open([]byte("---\nid: 01\nlinks:\ntype: sample\n---\nbody\n"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := d.Links().Add(domain.Link{
		Target: domain.ParseAddress("P"), Role: domain.RoleRef, Type: "preset",
	}); err != nil {
		t.Fatalf("add: %v", err)
	}
	got := string(d.Bytes())
	if again, err := Open([]byte(got)); err != nil {
		t.Fatalf("the note stopped being readable: %v\n%s", err, got)
	} else if links := Parse(domain.FileStat{Path: "D.md"}, []byte(again.Bytes())).Links; len(links) != 1 {
		t.Errorf("links = %v\n%s", links, got)
	}
}

func TestAddAndUpdateLinkWithLabelAndRole(t *testing.T) {
	doc, err := Open([]byte("---\ntitle: Bhagavad-gita\n---\n"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	// 1. Add child link with label "one"
	if err := doc.Links().Add(domain.Link{
		Target: domain.ParseAddress("Q"),
		Role:   domain.RoleChild,
		Label:  "one",
	}); err != nil {
		t.Fatalf("add link: %v", err)
	}
	parsed := Parse(domain.FileStat{Path: "Bhagavad-gita.md"}, doc.Bytes())
	if len(parsed.Links) != 1 || parsed.Links[0].Label != "one" || parsed.Links[0].Role != domain.RoleChild {
		t.Fatalf("unexpected parsed links after add: %+v", parsed.Links)
	}

	// 2. Update existing link to have label "two" and role "jump"
	if err := doc.Links().Add(domain.Link{
		Target: domain.ParseAddress("Q"),
		Role:   domain.RoleJump,
		Label:  "two",
	}); err != nil {
		t.Fatalf("update link: %v", err)
	}
	parsed = Parse(domain.FileStat{Path: "Bhagavad-gita.md"}, doc.Bytes())
	if len(parsed.Links) != 1 || parsed.Links[0].Label != "two" || parsed.Links[0].Role != domain.RoleJump {
		t.Fatalf("unexpected parsed links after update: %+v", parsed.Links)
	}

	// 3. Remove link
	if _, err := doc.Links().Remove(domain.LinkKey{Target: domain.ParseAddress("Q"), Role: domain.RoleJump}); err != nil {
		t.Fatalf("remove link: %v", err)
	}
	parsed = Parse(domain.FileStat{Path: "Bhagavad-gita.md"}, doc.Bytes())
	if len(parsed.Links) != 0 {
		t.Fatalf("expected 0 links after remove, got: %+v", parsed.Links)
	}
}

// A key written after the `links:` block is not inside the last entry's span,
// a trailing comment on that entry's last line included.
func TestAKeyAfterLinksSurvivesAnEditWithATrailingComment(t *testing.T) {
	raw := "---\nid: 01\nlinks:\n  - to: A\n    role: jump  # a note to self\ntags: [one, two]\n---\nbody\n"
	doc, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := doc.Links().Add(domain.Link{Target: domain.ParseAddress("B"), Role: domain.RoleRef}); err != nil {
		t.Fatalf("add link: %v", err)
	}

	got := string(doc.Bytes())
	if !strings.Contains(got, "tags: [one, two]") {
		t.Errorf("tags was lost\n%s", got)
	}
	if again, err := Open([]byte(got)); err != nil {
		t.Fatalf("the note stopped being readable: %v\n%s", err, got)
	} else if links := Parse(domain.FileStat{Path: "D.md"}, again.Bytes()).Links; len(links) != 2 {
		t.Errorf("links = %v\n%s", links, got)
	}
}

func TestAddLinkWithComplexLabelContainingColonsAndQuotes(t *testing.T) {
	doc, err := Open([]byte("---\ntitle: Srimad-Bhagavatam\n---\n"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	complexLabel := "Part 1: The Creation: Section A (with \"quotes\" & symbols 🚀)"
	if err := doc.Links().Add(domain.Link{
		Target: domain.ParseAddress("Canto1"),
		Role:   domain.RoleChild,
		Label:  complexLabel,
	}); err != nil {
		t.Fatalf("add link: %v", err)
	}

	parsed := Parse(domain.FileStat{Path: "Srimad-Bhagavatam.md"}, doc.Bytes())
	if len(parsed.Links) != 1 {
		t.Fatalf("expected 1 link, got %d", len(parsed.Links))
	}
	if parsed.Links[0].Label != complexLabel {
		t.Errorf("expected label %q, got %q", complexLabel, parsed.Links[0].Label)
	}
	if parsed.Links[0].Role != domain.RoleChild {
		t.Errorf("expected role child, got %v", parsed.Links[0].Role)
	}
}

// A link is retargeted in a note written in another script, and every byte
// outside the entry is unchanged.
func TestALinkMovesInANoteSavedInAnotherScript(t *testing.T) {
	for name, one := range map[string]struct{ raw, from, to, want string }{
		"cyrillic": {
			raw:  "---\nзаголовок: Мхи\nlinks:\n  - to: Папоротники\n    role: ref\n---\nтекст\n",
			from: "Папоротники", to: "Хвощи",
			want: "---\nзаголовок: Мхи\nlinks:\n  - to: Хвощи\n    role: ref\n---\nтекст\n",
		},
		"greek quoted": {
			raw:  "---\nτίτλος: Βρύα\nlinks:\n  - to: \"[[Φτέρες]]\"\n    role: ref\n---\nκείμενο\n",
			from: "[[Φτέρες]]", to: "Ισοέτες",
			want: "---\nτίτλος: Βρύα\nlinks:\n  - to: \"[[Ισοέτες]]\"\n    role: ref\n---\nκείμενο\n",
		},
		"chinese": {
			raw:  "---\n标题: 苔藓\nlinks:\n  - to: 蕨类\n    role: ref\n---\n正文\n",
			from: "蕨类", to: "木贼",
			want: "---\n标题: 苔藓\nlinks:\n  - to: 木贼\n    role: ref\n---\n正文\n",
		},
		"latin": {
			raw:  "---\ntitle: Mosses\nlinks:\n  - to: Ferns\n    role: ref\n---\ntext\n",
			from: "Ferns", to: "Horsetails",
			want: "---\ntitle: Mosses\nlinks:\n  - to: Horsetails\n    role: ref\n---\ntext\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := Open([]byte(one.raw))
			if err != nil {
				t.Fatalf("opening: %v", err)
			}
			moved, err := d.Links().Redirect(domain.ParseAddress(one.from), one.to)
			if err != nil {
				t.Fatalf("pointing: %v", err)
			}
			if moved != 1 {
				t.Fatalf("moved %d links, want 1", moved)
			}
			if got := string(d.Bytes()); got != one.want {
				t.Errorf("got %q, want %q", got, one.want)
			}
		})
	}
}

func TestBlockOfANoteWithoutEntriesIndentsByTwoSpaces(t *testing.T) {
	links := &yaml.Node{Kind: yaml.ScalarNode, Value: "links", Line: 1, Column: 1}
	for name, c := range map[string]struct {
		note      *Document
		wantFound bool
	}{
		"no links key":           {reopen(t, "---\nid: 01J8\n---\n"), false},
		"a key with no value":    {reopen(t, "---\nlinks:\n---\n"), true},
		"a key with no node":     {createDocumentWithLinks(links, nil), true},
		"a sequence of no items": {createDocumentWithLinks(links, &yaml.Node{Kind: yaml.SequenceNode, Line: 1, Column: 1}), true},
	} {
		t.Run(name, func(t *testing.T) {
			b, err := c.note.Links().block()
			if err != nil || b.isFound != c.wantFound || b.indent != "  " {
				t.Errorf("block = (%+v, %v), want isFound %v and an indent of two spaces", b, err, c.wantFound)
			}
		})
	}
}

func createDocumentWithLinks(key, value *yaml.Node) *Document {
	return &Document{front: &yamlBlock{
		text:    []byte("links:\n"),
		mapping: &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{key, value}},
	}}
}

func TestAnEmptyLinksKeyStaysWhenThereIsNothingToRemove(t *testing.T) {
	d := reopen(t, "---\nlinks:\n---\n")
	if n, err := d.Links().Remove(domain.LinkKey{Target: domain.ParseAddress("A")}); err != nil || n != 0 {
		t.Errorf("Remove = (%d, %v), want 0", n, err)
	}
	if !strings.Contains(string(d.Bytes()), "links:") {
		t.Errorf("Remove deleted the key: %q", d.Bytes())
	}
	if err := d.Links().SetOfType("preset", domain.Address{}, domain.RoleRef); err != nil {
		t.Errorf("SetOfType with an empty address: %v", err)
	}
	if !strings.Contains(string(d.Bytes()), "links:") {
		t.Errorf("SetOfType deleted the key: %q", d.Bytes())
	}
}

func TestReadBlockEntriesSkipsAnItemOutsideTheText(t *testing.T) {
	d := &Document{front: &yamlBlock{text: []byte("  - to: A\n    role: jump\n  - to: B\n    role: parent\n")}}
	entries, indent := d.Links().readBlockEntries(&yaml.Node{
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
	}, 25)
	if len(entries) != 2 || indent != "  " {
		t.Fatalf("readBlockEntries = (%d, %q), want (2, \"  \")", len(entries), indent)
	}
	if entries[0].start != 0 || entries[0].end != 25 {
		t.Errorf("the first entry is at %d..%d, want 0..25", entries[0].start, entries[0].end)
	}
	if entries[1].start != 25 || entries[1].end != 35 {
		t.Errorf("the second entry is at %d..%d, want 25..35", entries[1].start, entries[1].end)
	}
}

func TestReadBlockEntriesEndsAnEntryAtTheNextItemOrTheBlockEnd(t *testing.T) {
	createItem := func(target string) *yaml.Node {
		return &yaml.Node{
			Kind: yaml.MappingNode,
			Line: 2,
			Content: []*yaml.Node{
				{Value: "to", Line: 2, Column: 5},
				{Kind: yaml.MappingNode, Line: 4, Value: target},
			},
		}
	}
	d := &Document{front: &yamlBlock{text: []byte("links:\n  - to: A\n  - to: B\n  - to: C\n")}}
	entries, _ := d.Links().readBlockEntries(&yaml.Node{
		Kind:   yaml.SequenceNode,
		Column: 3,
		Content: []*yaml.Node{
			{Kind: yaml.MappingNode, Line: 5},
			createItem("A"),
			{Kind: yaml.MappingNode, Line: 3},
			createItem("C"),
		},
	}, 27)
	if len(entries) != 3 || entries[0].end != 17 || entries[2].end != 27 {
		t.Errorf("readBlockEntries = %+v, want three entries, the first to 17 and the last to 27", entries)
	}
}

func TestAddChangesOnlyTheEntryOfTheSameTargetAndType(t *testing.T) {
	d := reopen(t, "---\nlinks:\n  - to: A\n    role: ref\n    type: other\n  - to: A\n    role: ref\n    type: match\n---\n")
	if err := d.Links().Add(domain.Link{Target: domain.ParseAddress("A"), Type: "match", Role: domain.RoleJump}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	want := "---\nlinks:\n  - to: A\n    role: ref\n    type: other\n  - to: A\n    role: jump\n    type: match\n---\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAddRewritesAnEntryOnlyWhenItChanges(t *testing.T) {
	d := reopen(t, "---\nlinks:\n  - to: A\n    role: ref\n    type: other\n  - to: A # keep comment\n    role: parent\n    type: target\n    note: initial\n---\n")
	if err := d.Links().Add(domain.Link{
		Target: domain.ParseAddress("A"),
		Role:   domain.RoleParent,
		Type:   "target",
	}); err != nil {
		t.Fatalf("Add of the same link: %v", err)
	}
	if !strings.Contains(string(d.Bytes()), "# keep comment") {
		t.Errorf("Add of the same link rewrote the entry:\n%s", d.Bytes())
	}

	if err := d.Links().Add(domain.Link{
		Target: domain.ParseAddress("A"),
		Role:   domain.RoleChild,
		Type:   "target",
		Marker: domain.MarkerArrow,
		Note:   "updated",
	}); err != nil {
		t.Fatalf("Add of a changed link: %v", err)
	}
	got := string(d.Bytes())
	for _, want := range []string{"marker: arrow", "note: updated", "type: other"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in\n%s", want, got)
		}
	}
}

func TestSetKeepsTheFirstEntryOfTheTargetAndItsOtherAddress(t *testing.T) {
	d := reopen(t, "---\nlinks:\n  - to: Other\n    role: jump\n  - to: OldA\n    role: parent\n  - to: NewA\n    role: child\n---\n")
	if err := d.Links().Set(
		domain.Link{Target: domain.ParseAddress("NewA"), Role: domain.RoleRef},
		domain.ParseAddress("OldA"),
	); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got := string(d.Bytes())
	if !strings.Contains(got, "to: OldA\n    role: ref") || strings.Contains(got, "to: NewA") {
		t.Errorf("Set did not leave one entry at the first address:\n%s", got)
	}
}

func TestSetRefusesAnEntryWithAnUnknownKey(t *testing.T) {
	d := reopen(t, "---\nlinks:\n  - to: A\n    role: parent\n    custom: 1\n---\n")
	if err := d.Links().Set(domain.Link{Target: domain.ParseAddress("A"), Role: domain.RoleRef}); !errors.Is(err, ErrNotOwned) {
		t.Errorf("Set = %v, want ErrNotOwned", err)
	}
}

func TestRemoveWithARoleKeepsTheOtherEntries(t *testing.T) {
	d := reopen(t, "---\nlinks:\n  - to: A\n    role: parent\n  - to: B\n    role: child\n  - to: A\n    role: child\n---\n")
	n, err := d.Links().Remove(domain.LinkKey{Target: domain.ParseAddress("A"), Role: domain.RoleChild})
	if err != nil || n != 1 {
		t.Fatalf("Remove = (%d, %v), want 1", n, err)
	}
	if got := string(d.Bytes()); !strings.Contains(got, "role: parent") || !strings.Contains(got, "to: B") {
		t.Errorf("Remove deleted another entry:\n%s", got)
	}
}

func TestFindTypedEntriesCountsTheEntriesOfOtherTypes(t *testing.T) {
	typed, otherCount, err := findTypedEntries([]entry{
		{link: domain.Link{Type: "other"}, isReadable: true, isOwned: true},
		{link: domain.Link{Type: "preset"}, isReadable: true, isOwned: true},
	}, "preset")
	if err != nil || !reflect.DeepEqual(typed, []int{1}) || otherCount != 1 {
		t.Errorf("findTypedEntries = (%v, %d, %v), want ([1], 1, nil)", typed, otherCount, err)
	}
}

func TestFindTypedEntriesRefusesAnEntryWithAnUnknownKey(t *testing.T) {
	typed, otherCount, err := findTypedEntries([]entry{{
		link:       domain.Link{Target: domain.ParseAddress("A"), Type: "preset"},
		isReadable: true,
		isOwned:    false,
	}}, "preset")
	if !errors.Is(err, ErrNotOwned) || typed != nil || otherCount != 0 {
		t.Errorf("findTypedEntries = (%v, %d, %v), want (nil, 0, ErrNotOwned)", typed, otherCount, err)
	}
}

func TestSetOfTypeLeavesOneEntryOfTheType(t *testing.T) {
	d := reopen(t, "---\nlinks:\n  - to: P1\n    role: ref\n    type: preset\n  - to: P2\n    role: ref\n    type: preset\n---\n")
	if err := d.Links().SetOfType("preset", domain.ParseAddress("P3"), domain.RoleRef); err != nil {
		t.Fatalf("SetOfType: %v", err)
	}
	if got := string(d.Bytes()); strings.Count(got, "type: preset") != 1 || !strings.Contains(got, "to: P3") {
		t.Errorf("SetOfType did not leave one entry to P3:\n%s", got)
	}
}

func TestSetOfTypeWithAnEmptyAddressKeepsTheOtherTypes(t *testing.T) {
	d := reopen(t, "---\nlinks:\n  - to: A\n    role: ref\n    type: preset\n  - to: B\n    role: ref\n    type: other\n---\n")
	if err := d.Links().SetOfType("preset", domain.Address{}, ""); err != nil {
		t.Fatalf("SetOfType: %v", err)
	}
	if got, want := string(d.Bytes()), "---\nlinks:\n  - to: B\n    role: ref\n    type: other\n---\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestApplyLinkChangeReplacesOnlyTheGivenFields(t *testing.T) {
	original := domain.Link{
		Target: domain.ParseAddress("A"),
		Role:   domain.RoleParent,
		Type:   "t1",
		Note:   "w1",
		Label:  "l1",
		Marker: domain.MarkerArrow,
	}
	if got := applyLinkChange(original, domain.Link{}); got != original {
		t.Errorf("an empty change gave %+v, want %+v", got, original)
	}

	change := domain.Link{
		Role:   domain.RoleChild,
		Type:   "t2",
		Note:   "w2",
		Label:  "l2",
		Marker: domain.LinkMarker("custom"),
	}
	want := change
	want.Target = original.Target
	if got := applyLinkChange(original, change); got != want {
		t.Errorf("a full change gave %+v, want %+v", got, want)
	}
}

func TestUpdateChangesOnlyTheEntryOfTheTarget(t *testing.T) {
	d := reopen(t, "---\nlinks:\n  - to: Target\n    role: parent\n  - to: Other\n    role: jump\n---\n")
	if n, err := d.Links().Update(domain.ParseAddress("Target"), domain.Link{Role: domain.RoleChild}); err != nil || n != 1 {
		t.Errorf("Update = (%d, %v), want 1", n, err)
	}
}

func TestRedirectSkipsAnEntryItCannotRewrite(t *testing.T) {
	d := reopen(t, "---\nlinks:\n  - to: Target\n    role: parent\n  - to: Other\n    role: jump\n  - to: Target\n    role: unknown_role\n  - to: Target\n    role: parent\n    extra: 1\n---\n")
	if moved, err := d.Links().Redirect(domain.ParseAddress("Target"), "Moved"); err != nil || moved != 1 {
		t.Errorf("Redirect = (%d, %v), want 1", moved, err)
	}
}

func TestRedirectSkipsABlockScalarAndChangesTheEntryBeforeIt(t *testing.T) {
	d := reopen(t, "---\nlinks:\n  - to: Ferns\n    role: ref\n  - to: |-\n      Ferns\n    role: ref\n---\n")
	moved, err := d.Links().Redirect(domain.ParseAddress("Ferns"), "Mosses")
	if err != nil || moved != 1 {
		t.Fatalf("Redirect = (%d, %v), want 1", moved, err)
	}
	if got := string(d.Bytes()); !strings.Contains(got, "- to: Mosses\n") {
		t.Errorf("the first entry was not redirected: %q", got)
	}
}

func TestLinkOfReadsKeysAndNotValues(t *testing.T) {
	got := linkOf(&yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{Value: "label"},
			{Value: "to"},
			{Value: "to"},
			{Value: "Dest"},
			{Value: "orphan"},
		},
	})
	if got.Label != "to" || got.Target.Value != "Dest" {
		t.Errorf("linkOf = %+v, want the label to and the target Dest", got)
	}

	var item yaml.Node
	if err := yaml.Unmarshal([]byte("to: Target\ntype: to\nrole: ref\n"), &item); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got := linkOf(item.Content[0]); got.Target.Value != "Target" || got.Type != "to" || got.Role != domain.RoleRef {
		t.Errorf("linkOf = %+v, want the target Target, the type to and the role ref", got)
	}
}

func TestAnEntryWithoutATargetIsNotReadable(t *testing.T) {
	if isReadable(&yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{Value: "role"},
			{Value: "parent"},
		},
	}) {
		t.Error("isReadable without a target = true")
	}
}

func TestHasOnlyOwnedKeysIgnoresAKeyWithoutAValue(t *testing.T) {
	if hasOnlyOwnedKeys(&yaml.Node{Kind: yaml.ScalarNode}) {
		t.Error("hasOnlyOwnedKeys(scalar) = true")
	}
	for _, key := range []string{"to", "unowned"} {
		if !hasOnlyOwnedKeys(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Value: key}}}) {
			t.Errorf("hasOnlyOwnedKeys(%s without a value) = false", key)
		}
	}
}

func TestKeepLinkNotationKeepsOnlyClosedBrackets(t *testing.T) {
	for _, c := range []struct{ was, to, want string }{
		{"[[a", "B", "B"},
		{"a]]", "B", "B"},
		{"Old]]", "B", "B"},
		{"[[Old", "B", "B"},
		{"[[]]", "B", "[[B]]"},
		{"[[old|alias]]", "B", "[[B|alias]]"},
		{"[[Old#Section]]", "New", "[[New#Section]]"},
	} {
		if got := keepLinkNotation(c.was, c.to); got != c.want {
			t.Errorf("keepLinkNotation(%q, %q) = %q, want %q", c.was, c.to, got, c.want)
		}
	}
}
