package markdown_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/markdown"
)

// The brackets are written once and read twice: here, and in the window, where
// the editor underlines them and the renderer turns them into links. Both read
// this one corpus, and neither owns it.
const wikilinkCorpus = "../../protocol/testdata/wikilinks.json"

type wikilinkCase struct {
	Text  string   `json:"text"`
	Found []string `json:"found"`
}

func TestTheWikilinksInALineAreTheOnesTheSchemaReturns(t *testing.T) {
	raw, err := os.ReadFile(wikilinkCorpus)
	if err != nil {
		t.Fatal(err)
	}
	var cases []wikilinkCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("the corpus is empty")
	}

	for _, one := range cases {
		found := []string{}
		for _, w := range markdown.FindWikilinks(one.Text) {
			found = append(found, w.Target.String())
		}
		if !slices.Equal(found, one.Found) {
			t.Errorf("%q holds %v, want %v", one.Text, found, one.Found)
		}
	}
}

func TestAWikilinkReturnsWhereItExistsAndWhatIsInsideIt(t *testing.T) {
	found := markdown.FindWikilinks("Under [[Entropy|the other way]] it sits.")
	if len(found) != 1 {
		t.Fatalf("got %d wikilinks", len(found))
	}
	if found[0].At != 6 || found[0].To != 31 {
		t.Errorf("is at %d..%d", found[0].At, found[0].To)
	}
	if found[0].Inside != "Entropy|the other way" {
		t.Errorf("holds %q", found[0].Inside)
	}
}

func TestWikilinksInText_SkipsCodeAndReportsOffsets(t *testing.T) {
	text := "See [[Kite]].\n```\n[[Gnomon]]\n```\nThen `[[Sundial]]` and [[Entropy]]."

	found := markdown.FindTextWikilinks(text)

	var raws []string
	for _, one := range found {
		raws = append(raws, text[one.At:one.To])
	}
	if !slices.Equal(raws, []string{"[[Kite]]", "[[Entropy]]"}) {
		t.Errorf("found %q", raws)
	}
}

func TestWikilinksInTextReadsALineEndingInACarriageReturn(t *testing.T) {
	found := markdown.FindTextWikilinks("[[Kite]]\r\n[[Gnomon]]")

	if len(found) != 2 || found[1].At != 10 || found[1].Target.String() != "name://Gnomon" {
		t.Errorf("found %+v", found)
	}
}

func TestFindWikilinksSkipsEmptyAndUnclosedMarks(t *testing.T) {
	found := markdown.FindWikilinks("[[A]] text [[B]] and [[]] and [[[Good]] and `unclosed [[AfterUnclosed]]")

	var inside []string
	for _, one := range found {
		inside = append(inside, one.Inside)
	}
	if !slices.Equal(inside, []string{"A", "B", "Good", "AfterUnclosed"}) || found[1].At != 11 {
		t.Errorf("found %+v", found)
	}
}

func TestFindWikilinksReadsALinkRightAfterEmptyBrackets(t *testing.T) {
	found := markdown.FindWikilinks("[[]][[A]]")
	if len(found) != 1 || found[0].Inside != "A" {
		t.Errorf("found %+v", found)
	}
}

func TestWikilinksInTextSkipsAFenceAfterABlankFirstLine(t *testing.T) {
	found := markdown.FindTextWikilinks("\n```\n[[Ignored]]\n```\n[[Kept]]")
	if len(found) != 1 || found[0].Inside != "Kept" {
		t.Errorf("found %+v", found)
	}
}
