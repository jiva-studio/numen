package editor_test

import (
	"fmt"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestSearchNames_FindsTitleAndHeading(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\n\n# Entropy\n\n## Heat and work\n\nA reversible engine.\n",
		"Engines.md": "---\ntitle: Engines\n---\n\n# Engines\n",
	})
	find := func(query string) *v1.NameMatch {
		t.Helper()
		answer, err := client.SearchNames(t.Context(), connect.NewRequest(&v1.SearchNamesRequest{Query: query}))
		if err != nil {
			t.Fatal(err)
		}
		if len(answer.Msg.GetMatches()) == 0 {
			t.Fatalf("%q found nothing", query)
		}
		return answer.Msg.GetMatches()[0]
	}

	title := find("entro")
	if title.GetNote().GetTitle() != "Entropy" || title.GetHeading() != nil || len(title.GetRanges()) == 0 {
		t.Errorf("the title came back as %v", title)
	}
	heading := find("heat").GetHeading()
	if heading.GetText() != "Heat and work" || heading.GetLine() != 3 {
		t.Errorf("the heading came back as %v", heading)
	}
}

// TestANameSaysWhichOfFourTheNoteIs. The palette draws a typed note by its type.
func TestANameReturnsWhichOfFourTheNoteIs(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\n\n# Entropy\n",
		"Animals.md": "---\ntype: sample\ntitle: Animals\n---\n\n## Entropy of a llama\n",
	})

	answer, err := client.SearchNames(t.Context(), connect.NewRequest(&v1.SearchNamesRequest{Query: "entropy"}))
	if err != nil {
		t.Fatal(err)
	}

	types := map[string]string{}
	for _, one := range answer.Msg.GetMatches() {
		types[one.GetNote().GetPath()] = one.GetType()
	}
	want := map[string]string{
		"Entropy.md": "",
		"Animals.md": "sample",
	}
	for path, is := range want {
		if got, target := types[path]; !target || got != is {
			t.Errorf("the name found in %s is drawn as %v, want %v", path, got, is)
		}
	}
}

func TestSearchText_ReturnsTheNoteAndThePlaceOfTheText(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Daily.md": "---\ntype: preset\ntitle: Daily\n---\n\n# Daily\n\nNo engine beats a reversible engine.\n",
	})

	answer, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{
		Query: "reversible", Mode: v1.SearchMode_SEARCH_MODE_WORDS,
	}))
	if err != nil {
		t.Fatal(err)
	}

	found := answer.Msg.GetResults()
	if len(found) == 0 {
		t.Fatal("nothing found")
	}
	first := found[0]
	if first.GetPath() != "Daily.md" || first.GetNote().GetTitle() != "Daily" || first.GetType() != "preset" {
		t.Errorf("the result is of the note %q, %q, of type %q", first.GetPath(), first.GetNote().GetTitle(), first.GetType())
	}
	if len(first.GetMatchRanges()) == 0 {
		t.Error("the result has no range for the word")
	}
	if at := first.GetByteRange(); at.GetStart() < 0 || at.GetEnd() <= at.GetStart() {
		t.Errorf("the result is over the bytes %d to %d", at.GetStart(), at.GetEnd())
	}
}

// TestAResultReturnsWhatTheVaultContainsAtItsPath covers the list rendering: a note
// entry is reported as a note, and any other file as a file.
func TestAResultReturnsWhatTheVaultContainsAtItsPath(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Engines.md":          "---\ntitle: Engines\n---\n\n# Engines\n\nA book of engines.\n",
		"library/A Book.epub": string(testsupport.ReadBook(t)),
	})

	// The text of a book is extracted in the background, and the search returns
	// it once extraction has finished.
	kinds := map[string]bool{}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for {
		answer, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{
			Query: "book", Mode: v1.SearchMode_SEARCH_MODE_WORDS,
		}))
		if err != nil {
			t.Fatal(err)
		}
		clear(kinds)
		for _, one := range answer.Msg.GetResults() {
			kinds[one.GetPath()] = one.GetNote() != nil
		}
		if _, target := kinds["library/A Book.epub"]; target {
			break
		}
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatalf("the book text was not indexed in time, got %v", kinds)
		}
	}

	want := map[string]bool{
		"Engines.md":          true,
		"library/A Book.epub": false,
	}
	for path, is := range want {
		if got, targetVal := kinds[path]; !targetVal || got != is {
			t.Errorf("the passage out of %s came back as a note %v, want %v", path, got, is)
		}
	}
}

func TestSearchText_EachModeAnswersSeparately(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Engines.md": "---\ntitle: Engines\n---\n\n# Engines\n\nNo engine beats a reversible engine.\n",
	})

	// No model is set here, so the meaning half has nothing to answer with and
	// the words half answers on its own. Which is which is the handler's to get
	// right: both halves answer with the same shape.
	words, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{
		Query: "reversible", Mode: v1.SearchMode_SEARCH_MODE_WORDS,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(words.Msg.GetResults()) == 0 {
		t.Fatal("the words half found nothing for a word that is written")
	}

	meaning, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{
		Query: "reversible", Mode: v1.SearchMode_SEARCH_MODE_MEANING,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(meaning.Msg.GetResults()); got != 0 {
		t.Errorf("the meaning half answered %d times with no model set", got)
	}
}

// What a note is divided into, over the wire.

func TestANoteReturnsWhatItIsDividedInto(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\n\n# Entropy\n\n## Heat and work\n\nA reversible engine.\n",
	})

	answer, err := client.ListHeadings(t.Context(),
		connect.NewRequest(&v1.ListHeadingsRequest{Paths: []string{"Entropy.md"}}))
	if err != nil {
		t.Fatal(err)
	}

	found := answer.Msg.GetHeadings()
	if len(found) != 1 || found[0].GetPath() != "Entropy.md" {
		t.Fatalf("found = %+v, want the one note the filter named", found)
	}

	headings := found[0].GetHeadings()
	if len(headings) != 2 {
		t.Fatalf("headings = %+v, want the two the note carries", headings)
	}
	if headings[0].GetText() != "Entropy" || headings[0].GetLevel() != 1 {
		t.Errorf("the first is %+v", headings[0])
	}
	if headings[1].GetText() != "Heat and work" || headings[1].GetLevel() != 2 {
		t.Errorf("the second is %+v", headings[1])
	}
	if !(headings[0].GetLine() < headings[1].GetLine()) {
		t.Errorf("lines are %d and %d, want them in the order they stand",
			headings[0].GetLine(), headings[1].GetLine())
	}
}

// TestRelatedNotesReturnWhichOfThreeEachNoteIs covers typed notes: the graph
// renders each typed note as its type, and the response carries the type.
func TestRelatedNotesReturnWhichOfThreeEachNoteIs(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Ontology.md": "---\ntitle: Ontology\nlinks:\n  - to: Animals\n    role: child\n" +
			"  - to: Animal\n    role: child\n---\n\nan animal is a note\n",
		"Animals.md": "---\ntype: sample\ntitle: Animals\n---\n\n## Llama\n\n[[Animal]]\n",
		"Animal.md": "---\ntype: form\ntitle: Animal\ncolor: brown\n---\n\n" +
			"## Layout\n\n### Header\n\nan animal\n\n### Footer\n\nheight\n",
	})

	center, err := client.ListRelatedNotes(t.Context(),
		connect.NewRequest(&v1.ListRelatedNotesRequest{Paths: []string{"Ontology.md"}}))
	if err != nil {
		t.Fatal(err)
	}

	if is := graphOf(t, center.Msg).GetFocusType(); is != "" {
		t.Errorf("the note in focus is drawn as %v", is)
	}
	types := map[string]string{}
	for _, one := range graphOf(t, center.Msg).GetRelatedNotes() {
		types[one.GetNote().GetPath()] = one.GetType()
	}
	want := map[string]string{
		"Animals.md": "sample",
		"Animal.md":  "form",
	}
	for path, is := range want {
		if got, target := types[path]; !target || got != is {
			t.Errorf("the node %s is drawn as %v, want %v", path, got, is)
		}
	}

	// The focused note carries its type in the same way, when the graph is
	// centered on a typed note.
	item, err := client.ListRelatedNotes(t.Context(),
		connect.NewRequest(&v1.ListRelatedNotesRequest{Paths: []string{"Animals.md"}}))
	if err != nil {
		t.Fatal(err)
	}
	if is := graphOf(t, item.Msg).GetFocusType(); is != "sample" {
		t.Errorf("the sample in focus is drawn as %v", is)
	}
}

// TestListHeadings_RejectsTooManyPaths. A note carrying no headings is
// absent from the answer, so an answer cut to fit the ceiling would be one a
// caller cannot tell from a note with nothing in it.
func TestListHeadings_RejectsTooManyPaths(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\n\n# Entropy\n",
	})

	paths := make([]string, 0, 201)
	for i := range 201 {
		paths = append(paths, fmt.Sprintf("Note%03d.md", i))
	}

	_, err := client.ListHeadings(t.Context(),
		connect.NewRequest(&v1.ListHeadingsRequest{Paths: paths}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("err = %v, want an error of the paths named", err)
	}
}
