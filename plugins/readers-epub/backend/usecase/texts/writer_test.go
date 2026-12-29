package texts_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/segments"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/usecase/texts"
)

func newSpaceWith(path string, content []byte) *testsupport.Space {
	space := testsupport.NewSpace("vault")
	space.Vault.SetFile(path, content)
	return space
}

func newReportingWriter(t *testing.T, spaces *testsupport.Spaces, queue host.Queue, report func(what string, err error)) *texts.Writer {
	t.Helper()
	writer := texts.NewWriter(
		func(id domain.VaultID) texts.Vault { return spaces.Get(id).Vault },
		func(id domain.VaultID) host.TextVersions { return spaces.Get(id).Texts },
		queue, report)
	t.Cleanup(writer.Close)
	return writer
}

func newWriter(t *testing.T, spaces *testsupport.Spaces, queue host.Queue) *texts.Writer {
	t.Helper()
	return newReportingWriter(t, spaces, queue, func(what string, err error) { t.Errorf("%s: %v", what, err) })
}

func createText(t *testing.T, writer *texts.Writer, req texts.Request) {
	t.Helper()
	if err := writer.CreateText(t.Context(), req); err != nil {
		t.Fatalf("CreateText: %v", err)
	}
	writer.Wait()
}

func writeTextOf(t *testing.T, raw []byte) (*testsupport.Space, domain.VersionText) {
	t.Helper()
	space := newSpaceWith("book.epub", raw)
	createText(t, newWriter(t, testsupport.NewSpaces(space), testsupport.NewQueue()), texts.Request{Path: "book.epub"})
	return space, testsupport.ReadPutText(t, space, "book.epub")
}

func TestTheTextOfABookIsAVersionMadeFromTheFile(t *testing.T) {
	raw := testsupport.CreateImageEpub(t)
	book, err := epub.Read(raw)
	if err != nil {
		t.Fatal(err)
	}

	space, text := writeTextOf(t, raw)

	hash := domain.HashContent(raw)
	want := host.TextPut{Path: "book.epub", Key: "text", Kind: "book-text", InputHash: hash, InputSize: int64(len(raw))}
	puts := space.Texts.ListPuts()
	if len(puts) != 1 {
		t.Fatalf("the versions are %+v, want one", puts)
	}
	want.Segments = puts[0].Segments
	if !reflect.DeepEqual(puts[0], want) {
		t.Errorf("the version is %+v, want %+v", puts[0], want)
	}
	if text.Text != book.Text {
		t.Errorf("text %q, want the text the reader sets the book with, %q", text.Text, book.Text)
	}
	sections := text.GetHeadings()
	if len(sections) != len(book.Parts) {
		t.Fatalf("sections %v, want the %d parts the book names", sections, len(book.Parts))
	}
	for i, part := range book.Parts {
		if sections[i].Title != part.Title || sections[i].Offset != part.Offset {
			t.Errorf("section %d is %q at %d, want %q at %d", i, sections[i].Title, sections[i].Offset, part.Title, part.Offset)
		}
	}
	if got := text.Locate(strings.Index(text.Text, "Goodbye")); got != "Second part" {
		t.Errorf("Goodbye is located at %q, want Second part", got)
	}
}

func TestAFileWithNoReadableBookGetsNoVersion(t *testing.T) {
	for name, raw := range map[string][]byte{
		"corrupted.epub":   []byte("INVALID_EPUB_ZIP"),
		"locked.epub":      testsupport.CreateEncryptedEpub(t),
		"nocontainer.epub": testsupport.CreateZipWithoutContainer(t),
		"nopackage.epub":   testsupport.CreateZipEpub(t, nil),
		"emptytext.epub": testsupport.CreateZipEpub(t, map[string][]byte{
			"EPUB/package.opf": []byte(`<package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata/>
<manifest><item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/></manifest>
<spine><itemref idref="c1"/></spine></package>`),
			"EPUB/c1.xhtml": []byte(`<html><body>   </body></html>`),
		}),
	} {
		t.Run(name, func(t *testing.T) {
			space, queue := newSpaceWith(name, raw), testsupport.NewQueue()
			writer := newWriter(t, testsupport.NewSpaces(space), queue)

			createText(t, writer, texts.Request{Path: name})

			if puts := space.Texts.ListPuts(); len(puts) != 0 {
				t.Errorf("versions %v, want none", puts)
			}
			if tasks := queue.ListTasks(); len(tasks) != 0 {
				t.Errorf("tasks %+v, want none for unreadable book %s", tasks, name)
			}
		})
	}
}

func TestEachSegmentIsSelectedByTheCFIOfItsFirstCharacter(t *testing.T) {
	book, err := epub.Read(testsupport.CreateGuidedEpub(t))
	if err != nil {
		t.Fatal(err)
	}

	cut := segments.Cut(book.Text, book.Parts, book.ReadPlaces())

	var got []string
	for _, segment := range cut {
		selector, err := readCFISelector(segment.Selector)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, segment.Heading+"|"+firstWord(segment.Text)+"|"+selector.CFI)
	}
	want := []string{
		"|Prologue|epubcfi(/8/2!/4/2/1:0)",
		"|word|epubcfi(/8/2!/4/4/1:3)",
		"|ord|epubcfi(/8/2!/4/4/1:65539)",
		"|Epilogue|epubcfi(/8/4!/4/2/1:0)",
	}
	if strings.Join(got, ";") != strings.Join(want, ";") {
		t.Errorf("segments %q, want %q", got, want)
	}
}

func firstWord(text string) string {
	if words := strings.Fields(text); len(words) > 0 {
		return words[0]
	}
	return ""
}

func TestTheTextOfABookCarriesTheCFIOfItsCharacters(t *testing.T) {
	_, text := writeTextOf(t, testsupport.CreateImageEpub(t))

	selector, err := readCFISelector(text.GetSelector(strings.Index(text.Text, "Goodbye")))

	if err != nil || selector.CFI != "epubcfi(/6/4!/4/4/1:0)" {
		t.Errorf("the selector of Goodbye is %+v (%v), want epubcfi(/6/4!/4/4/1:0)", selector, err)
	}
}

func TestTheTextOfABookIsRecordedInTheVaultTheRequestNames(t *testing.T) {
	physics, chemistry := testsupport.NewSpace("Physics"), testsupport.NewSpace("Chemistry")
	chemistry.Vault.SetFile("book.epub", testsupport.CreateImageEpub(t))
	spaces := testsupport.NewSpaces(physics, chemistry)

	createText(t, newWriter(t, spaces, testsupport.NewQueue()), texts.Request{Vault: "Chemistry", Path: "book.epub"})

	if asked := spaces.TakeAskedIDs(); !slices.Equal(slices.Compact(asked), []domain.VaultID{"Chemistry"}) {
		t.Errorf("the writer asked for the vaults %q, want Chemistry only", asked)
	}
	if text := testsupport.ReadPutText(t, chemistry, "book.epub"); !strings.Contains(text.Text, "Goodbye") {
		t.Errorf("the text in Chemistry is %q, want the text of the book", text.Text)
	}
}

func TestCreateTextKeepsTheVaultActiveOnEntry(t *testing.T) {
	atlas, botany := testsupport.NewSpace("Atlas"), testsupport.NewSpace("Botany")
	atlas.Vault.SetFile("books/book.epub", testsupport.CreateImageEpub(t))
	botany.Vault.SetFile("books/book.epub", testsupport.CreateImageEpub(t))
	spaces, queue := testsupport.NewSpaces(atlas, botany), testsupport.NewQueue()
	writer := newWriter(t, spaces, queue)
	release := queue.Hold()

	if err := writer.CreateText(t.Context(), texts.Request{Path: "books/book.epub"}); err != nil {
		t.Fatal(err)
	}
	spaces.Show("Botany")
	release()
	writer.Wait()

	if inAtlas, inBotany := atlas.Texts.ListPuts(), botany.Texts.ListPuts(); len(inAtlas) != 1 || len(inBotany) != 0 {
		t.Errorf("the versions in Atlas are %+v and in Botany %+v, want one in Atlas", inAtlas, inBotany)
	}
}

func TestCreateTextWithNoShownVaultFails(t *testing.T) {
	space, queue := testsupport.NewSpace("vault"), testsupport.NewQueue()
	space.Vault.SetError("GetVault", host.ErrNoVault)
	writer := newWriter(t, testsupport.NewSpaces(space), queue)

	err := writer.CreateText(t.Context(), texts.Request{Path: "book.epub"})
	writer.Wait()

	if works, _ := queue.ListWorks(); err == nil || err.Error() != "get the shown vault: "+host.ErrNoVault.Error() || len(works) != 0 {
		t.Errorf("CreateText = %v with the works %+v, want the failure to get the vault and no work", err, works)
	}
}

func TestCreateTextWritesTheTextInATurnOfTheQueue(t *testing.T) {
	space, queue := newSpaceWith("books/book.epub", testsupport.CreateImageEpub(t)), testsupport.NewQueue()
	writer := newWriter(t, testsupport.NewSpaces(space), queue)
	release := queue.Hold()

	if err := writer.CreateText(t.Context(), texts.Request{Path: "books/book.epub"}); err != nil {
		t.Fatalf("CreateText: %v", err)
	}
	if reads := space.Vault.ListReads(); len(reads) != 0 {
		t.Fatalf("%v were read while the queue is held, want none", reads)
	}
	release()
	writer.Wait()

	if puts := space.Texts.ListPuts(); len(puts) != 1 {
		t.Errorf("versions %v after the turn, want the text of the book", puts)
	}
	works, releases := queue.ListWorks()
	if len(works) != 1 || works[0].IsUserStarted || releases != 1 {
		t.Errorf("the works are %+v with %d turns released, want one background work and its turn released", works, releases)
	}
	task := host.Task{ID: "text:books/book.epub", Title: "task.readText", Params: map[string]string{"file": "book.epub"}, Detail: "books/book.epub"}
	if reports := queue.ListReports(); !reflect.DeepEqual(reports, []host.Task{task}) {
		t.Errorf("the reports are %+v, want %+v", reports, task)
	}
	if tasks := queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("tasks %v after the text was written, want none", tasks)
	}
}

func TestTheWriterIgnoresARepeatedAndALateRequest(t *testing.T) {
	space, queue := newSpaceWith("book.epub", testsupport.CreateImageEpub(t)), testsupport.NewQueue()
	writer := newWriter(t, testsupport.NewSpaces(space), queue)
	request := texts.Request{Path: "book.epub"}
	release := queue.Hold()

	for range 2 {
		if err := writer.CreateText(t.Context(), request); err != nil {
			t.Fatal(err)
		}
	}
	release()
	writer.Wait()
	if puts := space.Texts.ListPuts(); len(puts) != 1 {
		t.Errorf("a request repeated while its text is written made the versions %+v, want one", puts)
	}

	writer.Close()
	createText(t, writer, request)
	if puts := space.Texts.ListPuts(); len(puts) != 1 {
		t.Errorf("a request after Close made the versions %+v, want the one of before", puts)
	}
}

func TestCloseStopsAWaitingTextWithNoFailedTask(t *testing.T) {
	space, queue := newSpaceWith("book.epub", testsupport.CreateImageEpub(t)), testsupport.NewQueue()
	writer := newWriter(t, testsupport.NewSpaces(space), queue)
	queue.Hold()
	if err := writer.CreateText(t.Context(), texts.Request{Path: "book.epub"}); err != nil {
		t.Fatal(err)
	}

	writer.Close()

	if puts, tasks := space.Texts.ListPuts(), queue.ListTasks(); len(puts) != 0 || len(tasks) != 0 {
		t.Errorf("Close made the versions %+v and the tasks %+v, want none", puts, tasks)
	}
}

func TestAChangedBookIsReadAgain(t *testing.T) {
	space := newSpaceWith("book.epub", testsupport.CreateImageEpub(t))
	writer := newWriter(t, testsupport.NewSpaces(space), testsupport.NewQueue())
	createText(t, writer, texts.Request{Path: "book.epub"})
	space.Vault.SetFile("book.epub", testsupport.CreateGuidedEpub(t))

	createText(t, writer, texts.Request{Path: "book.epub"})

	if text := testsupport.ReadPutText(t, space, "book.epub"); !strings.Contains(text.Text, "Prologue") {
		t.Errorf("the text of the changed book is %q, want the guided book's", text.Text)
	}
}
