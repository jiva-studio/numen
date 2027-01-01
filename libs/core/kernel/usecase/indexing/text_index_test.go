package indexing_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const bookPath = "library/book.epub"

func TestABookIsSplitIntoChunksRecordedWithTheRecipeThatSplitThem(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		sizes chunking.Sizes
	}{
		{"at the sizes configuration names none for", chunking.Sizes{}},
		{"at sizes of its own", chunking.Sizes{Large: 60, LargeOverlap: 10, Small: 20, SmallOverlap: 5}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			index, shelf := openBookIndex(t), libraryfake.NewLibrary()
			raw := libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 400), libraryfake.GetWords(libraryfake.GetSanskrit(), 400))
			shelf.Put(bookPath, domain.KindFile, raw, 1)

			extract := newIndexWithSizes(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, c.sizes)
			res, err := extract.Execute(ctx, libraryfake.GetFirst())
			if err != nil {
				t.Fatal(err)
			}
			if res.Seen != 1 || res.Recorded != 1 || res.Extracted != 1 || res.Unreadable != 0 {
				t.Errorf("the run reports %+v, want one book found, recorded and extracted", res)
			}
			if index.countExtractions(bookPath) != 1 {
				t.Errorf("the source was written %d times, want one write", index.countExtractions(bookPath))
			}

			source, _ := index.getSource(t, libraryfake.GetFirst(), bookPath)
			if want := chunking.GetTextVersionRecipe(c.sizes.Resolve()); source.Recipe != want {
				t.Errorf("recipe = %q, want %q", source.Recipe, want)
			}
			if source.ContentHash == "" {
				t.Error("nothing addresses the content the chunks were cut from")
			}
			if source.FileStat.Size != int64(len(raw)) ||
				!source.FileStat.ModTime.Equal(time.Unix(0, 1)) {
				t.Errorf("the source was recorded as %+v, want the file as it is", source.FileStat)
			}

			// A chunk keeps a place in the extracted text and not the text
			book, err := libraryfake.ReadBook(raw)
			if err != nil {
				t.Fatal(err)
			}
			located := 0
			small := indexfile.ListSmallChunks(ctx, t, index.db, libraryfake.GetFirst())
			large := map[int64]chunk.Record{}
			for _, c := range small {
				if got := domain.HashContent([]byte(getPlace(t, book.Text, c.Start, c.Length))); got != c.ChunkHash {
					t.Errorf("chunk %s has the hash %s and its place the hash %s", c.ChunkID, c.ChunkHash, got)
				}
				if strings.Contains(c.PlaceLabel, "Part 2") {
					located++
				}
				parent := index.getLargeChunk(t, libraryfake.GetFirst(), c.ChunkID)
				large[parent.Chunk] = parent
			}
			for _, c := range index.written.extractions[0].Chunks {
				if got := getPlace(t, book.Text, c.Start, c.Length); got != c.Text {
					t.Errorf("a large chunk says %q and its place holds %q", c.Text, got)
				}
			}
			if len(large) == 0 || len(small) == 0 {
				t.Errorf("%d large chunks and %d small ones, want both sizes", len(large), len(small))
			}
			if res.Chunks != len(large)+len(small) {
				t.Errorf("the run counted %d chunks and the index holds %d", res.Chunks, len(large)+len(small))
			}
			if located == 0 {
				t.Error("no chunk is where the book says it is: nothing carries the name of a part")
			}
		})
	}
}

func getPlace(t *testing.T, text string, start, length int) string {
	t.Helper()
	if start < 0 || start+length > len(text) {
		t.Fatalf("a chunk of %d bytes at %d lies outside the %d bytes of the text", length, start, len(text))
	}
	return text[start : start+length]
}

func TestABookThatWillNotParseDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()

	// The unreadable one sorts between the two books, so a run that stops at it
	// leaves the second uncut.
	shelf.Put("library/a.epub", domain.KindFile, libraryfake.CreateBook(t, "A", libraryfake.GetWords(libraryfake.GetSanskrit(), 200)), 1)
	shelf.Put("library/broken.epub", domain.KindFile, []byte("this is not an archive at all"), 1)
	shelf.Put("library/z.epub", domain.KindFile, libraryfake.CreateBook(t, "Z", libraryfake.GetWords(libraryfake.GetSanskrit(), 200)), 1)
	shelf.Put("notes/one.md", domain.KindNote, []byte("# One\n\nA note.\n"), 1)

	res, err := newIndex(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index).Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatalf("one book that will not parse ended the run: %v", err)
	}
	if res.Seen != 3 {
		t.Errorf("seen = %d, want the three books and not the note", res.Seen)
	}
	if res.Extracted != 2 || res.Unreadable != 1 {
		t.Errorf("the run reports %+v, want two books extracted and one unreadable", res)
	}
	for _, path := range []string{"library/a.epub", "library/z.epub"} {
		if !index.isCut(t, libraryfake.GetFirst(), path) {
			t.Errorf("%s was not cut", path)
		}
	}
	if index.isCut(t, libraryfake.GetFirst(), "library/broken.epub") {
		t.Error("something that is not a book was cut into chunks")
	}
	if got := shelf.Reads["library/broken.epub"]; got != 1 {
		t.Errorf("the unreadable book was read %d times, want one attempt in a run", got)
	}
	broken, recognized := index.getSource(t, libraryfake.GetFirst(), "library/broken.epub")
	if !recognized {
		t.Error("the file the vault holds is not a source the index knows about")
	}
	if broken.Recipe != "" {
		t.Errorf("a file nothing could read claims to have been cut by %q", broken.Recipe)
	}
	if index.isCut(t, libraryfake.GetFirst(), "notes/one.md") {
		t.Error("a note was cut by the pass over books")
	}
}

func TestWhatHasNotChangedIsNotOpenedAgain(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 300)), 1)

	extract := newIndex(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	if _, err := extract.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	}
	reads := shelf.Reads[bookPath]

	res, err := extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Unchanged != 1 || res.Recorded != 0 || res.Extracted != 0 {
		t.Errorf("the second run reports %+v, want the book skipped on its fingerprint", res)
	}
	if shelf.Reads[bookPath] != reads {
		t.Errorf("the file was read %d times over two runs, want %d", shelf.Reads[bookPath], reads)
	}
	if index.countExtractions(bookPath) != 1 {
		t.Errorf("the source was written %d times, want the one write", index.countExtractions(bookPath))
	}

	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 400)), 2)
	res, err = extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Recorded != 1 || res.Extracted != 1 {
		t.Errorf("the run after the file changed reports %+v, want it read again", res)
	}
	if index.countExtractions(bookPath) != 2 {
		t.Errorf("the source was written %d times, want a second write", index.countExtractions(bookPath))
	}
}

func TestIndex_RecipeFollowsSizesAndDrivesStaleness(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	one := chunking.Sizes{Large: 100, LargeOverlap: 20, Small: 20, SmallOverlap: 5}
	other := one
	other.Small = 21

	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 300)), 1)

	extract := newIndexWithSizes(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, one)
	if _, err := extract.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	}

	stale, err := index.db.Chunks().Sources().GetSourcesWithOtherRecipe(ctx, libraryfake.GetFirst().ID, domain.KindFile, []string{chunking.GetTextVersionRecipe(other.Resolve())}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 1 || stale[0] != bookPath {
		t.Errorf("%v were cut by another recipe, want the one book", stale)
	}

	extract = newIndexWithSizes(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, other)
	res, err := extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Extracted != 1 || res.Recorded != 0 {
		t.Errorf("the run at other sizes reports %+v, want the book cut again and nothing recorded", res)
	}
	if index.countExtractions(bookPath) != 2 {
		t.Errorf("the source was written %d times, want the cut at each of the two sizes", index.countExtractions(bookPath))
	}
	recut, _ := index.getSource(t, libraryfake.GetFirst(), bookPath)
	if want := chunking.GetTextVersionRecipe(other.Resolve()); recut.Recipe != want {
		t.Errorf("recipe = %q, want %q", recut.Recipe, want)
	}

	if _, err := extract.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	}
	if index.countExtractions(bookPath) != 2 {
		t.Errorf("a run at the sizes already used wrote the source again, %d writes in all", index.countExtractions(bookPath))
	}
}

func TestExtractionStaysInsideItsVault(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index := openBookIndex(t)

	shelves := libraryfake.Vaults{libraryfake.GetFirst().ID: libraryfake.NewLibrary(), libraryfake.GetSecond().ID: libraryfake.NewLibrary()}
	shelves[libraryfake.GetFirst().ID].Put("library/sanskrit.epub", domain.KindFile,
		libraryfake.CreateBook(t, "Sanskrit", libraryfake.GetWords(libraryfake.GetSanskrit(), 300), libraryfake.GetWords(libraryfake.GetSanskrit(), 300)), 1)
	shelves[libraryfake.GetSecond().ID].Put("library/latin.epub", domain.KindFile,
		libraryfake.CreateBook(t, "Latin", libraryfake.GetWords(libraryfake.GetLatin(), 300), libraryfake.GetWords(libraryfake.GetLatin(), 300)), 1)

	extract := newIndex(shelves, index)
	for _, v := range []domain.Vault{libraryfake.GetFirst(), libraryfake.GetSecond()} {
		if _, err := extract.Execute(ctx, v); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		vault  domain.Vault
		path   string
		holds  string
		absent string
	}{
		{libraryfake.GetFirst(), "library/sanskrit.epub", libraryfake.GetSanskrit()[0], libraryfake.GetLatin()[0]},
		{libraryfake.GetSecond(), "library/latin.epub", libraryfake.GetLatin()[0], libraryfake.GetSanskrit()[0]},
	}
	for _, c := range cases {
		t.Run(c.vault.Name, func(t *testing.T) {
			chunks := indexfile.ListSmallChunks(ctx, t, index.db, c.vault)
			if len(chunks) == 0 {
				t.Fatalf("%s holds no chunk that carries a vector", c.vault.Name)
			}
			for _, one := range chunks {
				if one.Path != c.path {
					t.Fatalf("%s holds a chunk of %s", c.vault.Name, one.Path)
				}
			}
			if found := index.findWord(ctx, t, c.vault, c.holds); len(found) == 0 {
				t.Errorf("no chunk of %s holds %q, a word of its book", c.vault.Name, c.holds)
			}
			if found := index.findWord(ctx, t, c.vault, c.absent); len(found) != 0 {
				t.Errorf("%d chunks of %s hold %q, a word of the other vault", len(found), c.vault.Name, c.absent)
			}
			recognized, err := index.db.Chunks().Sources().GetFileStats(ctx, c.vault.ID, domain.KindFile)
			if err != nil {
				t.Fatal(err)
			}
			if len(recognized) != 1 || recognized[c.path].Path != c.path {
				t.Errorf("%s knows about %v, want its own book alone", c.vault.Name, recognized)
			}
		})
	}
}

// Removal takes a book's source row and every chunk cut from it out of the
// index. The text of a passage is read from its file, so a passage naming a file
// that is gone can answer nothing.
func TestABookTheVaultNoLongerContainsIsTakenOut(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()

	shelf.Put("library/kept.epub", domain.KindFile, libraryfake.CreateBook(t, "Kept", libraryfake.GetWords(libraryfake.GetSanskrit(), 200)), 1)
	shelf.Put("library/gone.epub", domain.KindFile, libraryfake.CreateBook(t, "Gone", libraryfake.GetWords(libraryfake.GetLatin(), 200)), 1)

	extract := newIndex(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	if _, err := extract.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	}
	if !index.isCut(t, libraryfake.GetFirst(), "library/gone.epub") {
		t.Fatal("the book was not cut, so its removal proves nothing")
	}

	delete(shelf.Files, "library/gone.epub")

	res, err := extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 {
		t.Errorf("removed = %d, want the one book the vault no longer holds", res.Removed)
	}
	if _, recognized := index.getSource(t, libraryfake.GetFirst(), "library/gone.epub"); recognized {
		t.Error("a book the vault does not hold is still a source the index knows about")
	}
	if index.isCut(t, libraryfake.GetFirst(), "library/gone.epub") {
		t.Error("the chunks of a book that is gone are still in the index")
	}

	// The one that stayed is untouched: removal names paths.
	if _, recognizedVal := index.getSource(t, libraryfake.GetFirst(), "library/kept.epub"); !recognizedVal {
		t.Error("the book that is still there was taken out as well")
	}
	if !index.isCut(t, libraryfake.GetFirst(), "library/kept.epub") {
		t.Error("the chunks of the book that is still there were taken out as well")
	}
}

// A file whose content changed while its size and modification time did not is
// skipped: the index compares only those three. An archive restored by `unzip`
// and a tree synced by `rsync -tc` both produce this, and the chunks then
// describe text the file does not contain. Rebuilding the index reads every file.
func TestRebuildingTheIndexReadsEveryFile(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()

	was := libraryfake.GetWords(libraryfake.GetLatin(), 200)
	// Other words, letter for letter, so the size is the same one.
	now := strings.Map(func(r rune) rune {
		if r == 'a' {
			return 'e'
		}
		return r
	}, was)
	before, after := libraryfake.CreateBook(t, "A", was), libraryfake.CreateBook(t, "A", now)
	if len(before) != len(after) || string(before) == string(after) {
		t.Fatalf("the two books are %d and %d bytes, and this asks about equal ones",
			len(before), len(after))
	}

	shelf.Put("library/A.epub", domain.KindFile, before, 1)

	extract := newIndex(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	if res, err := extract.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	} else if res.Extracted != 1 {
		t.Fatalf("read %d books", res.Extracted)
	}

	shelf.Put("library/A.epub", domain.KindFile, after, 1)

	if res, err := extract.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	} else if res.Unchanged != 1 || res.Extracted != 0 {
		t.Errorf("the fingerprint is the path, the size and the time: %+v", res)
	}

	deps := newIndexDeps(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	deps.ShouldRebuildIndex = true
	if res, err := indexing.NewIndex(deps).Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	} else if res.Extracted != 1 {
		t.Errorf("rebuilding read %d books: %+v", res.Extracted, res)
	}
}

const talkPath = "talks/a lecture.mp3"

func timedParts() []domain.TextSegment {
	return []domain.TextSegment{
		{Text: libraryfake.GetWords(libraryfake.GetSanskrit(), 200) + "\n", Selector: `{"t":[1.5,4]}`},
		{Text: libraryfake.GetWords(libraryfake.GetLatin(), 200) + "\n", Selector: `{"t":[5025,5030]}`},
	}
}

// A recording with no text version is a source identified by its name, with
// nothing to split into chunks.
func TestARecordingWithNoVersionIsASourceWithNoChunks(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(talkPath, domain.KindFile, []byte("ID3 and then the samples"), 1)

	extract, _ := newIndexWithTexts(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	res, err := extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Seen != 1 || res.Recorded != 1 || res.Unreadable != 1 {
		t.Errorf("the run reports %+v, want the recording found, recorded and without text", res)
	}
	if res.Chunks != 0 || res.Extracted != 0 {
		t.Errorf("the run cut %d chunks out of a recording with no text", res.Chunks)
	}
	if _, target := index.getSource(t, libraryfake.GetFirst(), talkPath); !target {
		t.Error("the vault holds a recording the index does not")
	}
}

func TestIndexRecordsAFileWithNoTextSourceWithoutChunks(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put("pictures/cover.sample", domain.KindFile, []byte("pixels"), 1)

	run, texts := newIndexWithTexts(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	texts.leaveOut("pictures/cover.sample")
	res, err := run.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Seen != 1 || res.Recorded != 1 || res.Extracted != 0 || res.Unreadable != 0 {
		t.Errorf("the run reports %+v, want the file recorded and nothing cut", res)
	}
	src, isIndexed := index.getSource(t, libraryfake.GetFirst(), "pictures/cover.sample")
	if !isIndexed {
		t.Fatal("the index holds no source for a file that has no text")
	}
	if src.ContentHash != "" || src.Producer != "" {
		t.Errorf("the source of a file with no text is %+v, want no content hash and no producer", src)
	}
	if index.isCut(t, libraryfake.GetFirst(), "pictures/cover.sample") {
		t.Error("a file with no text has chunks")
	}
	if _, err := run.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	}
	if n := index.countExtractions("pictures/cover.sample"); n != 1 {
		t.Errorf("a file with no text was written %d times over two runs, want once", n)
	}
}

func TestFileTextSearchPreservesByteRanges(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	v := libraryfake.GetFirst()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, []byte("page image"), 1)
	run, texts := newIndexWithTexts(libraryfake.Vaults{v.ID: shelf}, index)
	const prefix = "\u3000"
	parts := []domain.TextSegment{
		{Text: prefix},
		{Heading: "Year", Text: "1986\n", LineConfidence: &domain.LineConfidence{Length: 4, Score: 0}},
		{Heading: "Identifier", Text: "93800124\n"},
		{Heading: "Code", Text: "x:=f(42);\n", LineConfidence: &domain.LineConfidence{Length: 9, Score: 0.875}},
	}
	texts.put(v, bookPath, bookReader, "recognition", parts)
	if _, err := run.Execute(ctx, v); err != nil {
		t.Fatal(err)
	}
	offset := len(prefix)
	for _, part := range parts[1:] {
		word := strings.TrimSpace(part.Text)
		found := index.findWord(ctx, t, v, word)
		if len(found) != 1 || found[0].Path != bookPath || found[0].Start != offset || found[0].Length != len(word) {
			t.Errorf("search for %q returned %+v, want %s at byte %d for %d bytes", word, found, bookPath, offset, len(word))
		}
		offset += len(part.Text)
	}
}

func TestFileTextAddedLaterIsChunked(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(talkPath, domain.KindFile, []byte("ID3 and then the samples"), 1)

	run, texts := newIndexWithTexts(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	texts.leaveOut(talkPath)
	if _, err := run.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	}
	texts.takeIn(talkPath)
	texts.put(libraryfake.GetFirst(), talkPath, "test.transcriber", "transcript", timedParts())
	res, err := run.IndexOne(ctx, libraryfake.GetFirst(), talkPath)
	if err != nil {
		t.Fatal(err)
	}
	if res.Extracted != 1 || res.Chunks == 0 {
		t.Errorf("the text supplied later was not cut: %+v", res)
	}
	if !index.isCut(t, libraryfake.GetFirst(), talkPath) {
		t.Error("the file has no chunks after its text was supplied")
	}
}

// The live version of a recording is its text.
func TestARecordingIsSplitFromItsLiveVersion(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(talkPath, domain.KindFile, []byte("ID3 and then the samples"), 1)

	extract, texts := newIndexWithTexts(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	transcript := texts.put(libraryfake.GetFirst(), talkPath, "test.transcriber", "transcript", timedParts())
	res, err := extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Extracted != 1 || res.Chunks == 0 {
		t.Fatalf("the run reports %+v, want the recording cut into chunks", res)
	}
	src, _ := index.getSource(t, libraryfake.GetFirst(), talkPath)
	if src.Producer != string(transcript.GetID()) {
		t.Errorf("the source names %q as the version it was cut from, want %q", src.Producer, transcript.GetID())
	}
	if want := chunking.GetTextVersionRecipe(chunking.Sizes{}.Resolve()); src.Recipe != want {
		t.Errorf("recipe = %q, want %q", src.Recipe, want)
	}
}

// A version that stops being the live one leaves its chunks pending: the next run
// splits the file from the current live version, or stores no chunks for it.
func TestSourceExtractedFromOutdatedVersionIsExtractedAgain(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(talkPath, domain.KindFile, []byte("ID3 and then the samples"), 1)

	extract, texts := newIndexWithTexts(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	texts.put(libraryfake.GetFirst(), talkPath, "test.transcriber", "transcript", timedParts())
	if _, err := extract.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	}
	if !index.isCut(t, libraryfake.GetFirst(), talkPath) {
		t.Fatal("the recording was not cut, so dropping its version proves nothing")
	}

	texts.drop(talkPath)
	res, err := extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Outdated != 1 || res.Unreadable != 1 {
		t.Errorf("the run reports %+v, want the source outdated and left without text", res)
	}
	if index.isCut(t, libraryfake.GetFirst(), talkPath) {
		t.Error("the chunks of a version that is not live are still in the index")
	}
	if got, _ := index.getSource(t, libraryfake.GetFirst(), talkPath); got.Producer != "" {
		t.Errorf("the source still names %q as its version", got.Producer)
	}
}

// ExtractOne is the cut the index makes when a file's versions change.
func TestExtractOneUsesTheLiveVersion(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(talkPath, domain.KindFile, []byte("ID3 and then the samples"), 1)

	extract, texts := newIndexWithTexts(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	if _, err := extract.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	}
	transcript := texts.put(libraryfake.GetFirst(), talkPath, "test.transcriber", "transcript", timedParts())
	if _, err := extract.IndexOne(ctx, libraryfake.GetFirst(), talkPath); err != nil {
		t.Fatal(err)
	}
	if got, _ := index.getSource(t, libraryfake.GetFirst(), talkPath); got.Producer != string(transcript.GetID()) {
		t.Fatalf("the source names %q, want %q", got.Producer, transcript.GetID())
	}
	if !index.isCut(t, libraryfake.GetFirst(), talkPath) {
		t.Fatal("the new version was not cut")
	}
}

// A provider that cannot respond is one failed source: it is reported to the
// error handler and the run continues.
func TestATextThatCannotBeReadIsReportedAndTheRunGoesOn(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 200)), 1)

	extract, texts := newIndexWithTexts(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	texts.failure = errors.New("the plugin is not running")
	var errs []error
	extract = indexing.NewHandlingIndex(extract, func(err error) { errs = append(errs, err) }, nil)
	res, err := extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatalf("a provider that failed ended the run: %v", err)
	}
	if res.Unreadable != 1 || len(errs) != 1 {
		t.Fatalf("the run reports %+v and the handler got %v, want one unreadable source reported", res, errs)
	}
}

const linkPath = "links/tidal mill.md"

// A note whose chunks were cut from a text version is read from its own file
// again once the version is deleted, and a note no version was cut for is left
// to the notes pass.
func TestANoteWhoseVersionIsDeletedIsReadAsANoteAgain(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(linkPath, domain.KindNote, []byte("---\nurl: http://tidal-mills.test\n---\n"), 1)
	shelf.Put("notes/plain.md", domain.KindNote, []byte("# Plain\n\nA note.\n"), 1)

	extract, texts := newIndexWithTexts(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	var reread []string
	extract = indexing.NewHandlingIndex(extract, nil, func(_ context.Context, _ domain.Vault, path string) error {
		reread = append(reread, path)
		return nil
	})
	texts.put(libraryfake.GetFirst(), linkPath, "test.importer", "article", timedParts())
	if _, err := extract.IndexOne(ctx, libraryfake.GetFirst(), linkPath); err != nil {
		t.Fatal(err)
	}
	if !index.isCut(t, libraryfake.GetFirst(), linkPath) {
		t.Fatal("the link note was not cut from its version, so deleting it proves nothing")
	}

	texts.drop(linkPath)
	if _, err := extract.IndexOne(ctx, libraryfake.GetFirst(), linkPath); err != nil {
		t.Fatal(err)
	}
	if _, err := extract.IndexOne(ctx, libraryfake.GetFirst(), "notes/plain.md"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(reread, []string{linkPath}) {
		t.Errorf("the notes read again are %v, want only %s", reread, linkPath)
	}
}

func TestExecuteIndexesNoteTextVersion(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	shelf.Put(linkPath, domain.KindNote, []byte("---\nurl: http://tidal-mills.test\n---\n"), 1)
	shelf.Put("notes/plain.md", domain.KindNote, []byte("# Plain\n\nA note.\n"), 1)

	extract, texts := newIndexWithTexts(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	var reread []string
	extract = indexing.NewHandlingIndex(extract, nil, func(_ context.Context, _ domain.Vault, path string) error {
		reread = append(reread, path)
		return nil
	})
	article := texts.put(libraryfake.GetFirst(), linkPath, "test.importer", "article", timedParts())

	res, err := extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Seen != 1 || res.Recorded != 1 || res.Extracted != 1 {
		t.Fatalf("first run reports %+v, want only the link note seen, recorded and extracted", res)
	}
	if got, _ := index.getSource(t, libraryfake.GetFirst(), linkPath); got.Producer != string(article.GetID()) {
		t.Errorf("producer = %q, want %q", got.Producer, article.GetID())
	}

	res, err = extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Seen != 1 || res.Unchanged != 1 || res.Extracted != 0 {
		t.Errorf("second run reports %+v, want the link note unchanged", res)
	}

	texts.drop(linkPath)
	res, err = extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Outdated != 1 || !slices.Equal(reread, []string{linkPath}) {
		t.Errorf("run after dropping the version reports %+v and reread %v", res, reread)
	}
}

func TestAnAbsentBookIsNotOpenedAndIsIndexedOnceItsBytesArrive(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	raw := libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 300))
	shelf.PutAbsent(bookPath, domain.KindFile, int64(len(raw)), 1)
	extract := newIndex(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)

	res, err := extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if shelf.Reads[bookPath] != 0 || res.Extracted != 0 || res.Unreadable != 0 || res.Removed != 0 {
		t.Errorf("the run over an absent book reports %+v with %d reads, want the book left alone", res, shelf.Reads[bookPath])
	}
	if _, isSource := index.getSource(t, libraryfake.GetFirst(), bookPath); isSource || index.countExtractions(bookPath) != 0 {
		t.Error("an absent book was recorded as a source")
	}

	shelf.Fill(bookPath, raw)
	res, err = extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if res.Extracted != 1 || !index.isCut(t, libraryfake.GetFirst(), bookPath) {
		t.Errorf("the run after the fill reports %+v, want the book extracted", res)
	}
}

func TestABookThatBecomesAbsentKeepsItsChunksAndIsNotReadAgain(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openBookIndex(t), libraryfake.NewLibrary()
	raw := libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 300))
	shelf.Put(bookPath, domain.KindFile, raw, 1)
	extract := newIndex(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	if _, err := extract.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	}
	reads := shelf.Reads[bookPath]

	shelf.PutAbsent(bookPath, domain.KindFile, int64(len(raw)), 1)
	res, err := extract.Execute(ctx, libraryfake.GetFirst())
	if err != nil {
		t.Fatal(err)
	}
	if shelf.Reads[bookPath] != reads || res.Removed != 0 || !index.isCut(t, libraryfake.GetFirst(), bookPath) {
		t.Errorf("after the eviction the run reports %+v with %d reads, want the chunks kept and no read", res, shelf.Reads[bookPath])
	}
}
