package editor_test

import (
	"fmt"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestANoteIsFoundByName(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\n\n# Entropy\n\n## Heat and work\n\nA reversible engine.\n",
		"Engines.md": "---\ntitle: Engines\n---\n\n# Engines\n",
	})

	answer, err := client.SearchNames(t.Context(), connect.NewRequest(&v1.SearchNamesRequest{Query: "entro"}))
	if err != nil {
		t.Fatal(err)
	}

	found := answer.Msg.GetMatches()
	if len(found) == 0 {
		t.Fatal("a word still being typed found no name")
	}
	first := found[0]
	if first.GetNote().GetTitle() != "Entropy" {
		t.Errorf("the first answer is %q, want the note called that", first.GetNote().GetTitle())
	}
	if first.GetHeading() != nil {
		t.Errorf("a title matched, and the answer carries heading %+v", first.GetHeading())
	}
	if len(first.GetRanges()) == 0 {
		t.Error("the answer says nothing about where it matched")
	}
}

func TestAHeadingIsFoundWithTheLineItExistsOn(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\n\n# Entropy\n\n## Heat and work\n\nA reversible engine.\n",
	})

	answer, err := client.SearchNames(t.Context(), connect.NewRequest(&v1.SearchNamesRequest{Query: "heat"}))
	if err != nil {
		t.Fatal(err)
	}

	found := answer.Msg.GetMatches()
	if len(found) != 1 {
		t.Fatalf("%d answers, want the one heading: %+v", len(found), found)
	}
	heading := found[0].GetHeading()
	if heading.GetText() != "Heat and work" {
		t.Errorf("the answer is heading %q", heading.GetText())
	}
	if heading.GetLine() < 0 {
		t.Errorf("the heading is on line %d, which is no line", heading.GetLine())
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

// TestAResultReturnsWhichOfFourItsNoteIs. A search result is drawn with the mark of the
// note it was read out of.
func TestAResultReturnsWhichOfFourItsNoteIs(t *testing.T) {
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
	if is := found[0].GetType(); is != "preset" {
		t.Errorf("the passage is drawn as %v, want the preset it was read out of", is)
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

func TestAResultReturnsWhichNoteItCameOutOf(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Engines.md": "---\ntitle: Engines\n---\n\n# Engines\n\nNo engine beats a reversible engine.\n",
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
	if first.GetNote().GetTitle() != "Engines" {
		t.Errorf("the passage says it came out of %q", first.GetNote().GetTitle())
	}
	if first.GetPath() == "" {
		t.Error("the passage says nothing about where it came from")
	}
	if len(first.GetMatchRanges()) == 0 {
		t.Error("the passage says nothing about where the word typed is in it")
	}
}

// A hit is a location in a source, and the response carries that location,
// which the client uses to open the source there.
func TestAResultReturnsWhereInItsSourceItExists(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Engines.md": "---\ntitle: Engines\n---\n\n# Engines\n\nNo engine beats a reversible engine.\n",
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
	pos := first.GetByteRange()
	if pos.GetEnd() <= pos.GetStart() {
		t.Errorf("the passage is over no text: %d to %d", pos.GetStart(), pos.GetEnd())
	}
	if pos.GetStart() < 0 {
		t.Errorf("the passage begins at %d", pos.GetStart())
	}
}

func TestSearchNames_HonorsLimit(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"a.md": "# Entropy one\n",
		"b.md": "# Entropy two\n",
		"c.md": "# Entropy three\n",
	})

	answer, err := client.SearchNames(t.Context(), connect.NewRequest(&v1.SearchNamesRequest{
		Query: "entropy", Limit: 2,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(answer.Msg.GetMatches()); got != 2 {
		t.Errorf("%d answers for a limit of 2", got)
	}
}

func TestSearchText_BlankQueryReturnsNothing(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{"a.md": "# Entropy\n"})

	for _, query := range []string{"", "   "} {
		answer, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{Query: query, Mode: v1.SearchMode_SEARCH_MODE_WORDS}))
		if err != nil {
			t.Fatalf("%q: %v", query, err)
		}
		if got := len(answer.Msg.GetResults()); got != 0 {
			t.Errorf("%q was answered with %d passages", query, got)
		}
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

func TestListHeadings_DeduplicatesPaths(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\n\n# Entropy\n",
	})

	answer, err := client.ListHeadings(t.Context(), connect.NewRequest(&v1.ListHeadingsRequest{
		Paths: []string{"Entropy.md", "Entropy.md", "Entropy.md"},
	}))
	if err != nil {
		t.Fatal(err)
	}

	if found := answer.Msg.GetHeadings(); len(found) != 1 {
		t.Errorf("found = %+v, want one entry for the one note", found)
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

func TestANoteCarryingNoHeadingIsAbsent(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Plain.md": "---\ntitle: Plain\n---\n\nProse and nothing else.\n",
	})

	answer, err := client.ListHeadings(t.Context(), connect.NewRequest(&v1.ListHeadingsRequest{
		Paths: []string{"Plain.md", "Gone.md"},
	}))
	if err != nil {
		t.Fatal(err)
	}

	if found := answer.Msg.GetHeadings(); len(found) != 0 {
		t.Errorf("found = %+v, want nothing for a note with no headings", found)
	}
}
