package extract_test

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/pdf"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/textlayer"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/extract"
)

// TestMain makes the folder the pools of the tests keep the compiled PDFium in.
func TestMain(m *testing.M) {
	os.Exit(testsupport.Run(m))
}

func newSpaceWith(path string, content []byte) *testsupport.Space {
	space := testsupport.NewSpace("vault")
	space.Vault.SetFile(path, content)
	return space
}

func writeLayerOf(t *testing.T, path, fixture string) (*testsupport.Space, []byte) {
	t.Helper()
	raw := testsupport.ReadFixture(t, fixture)
	space := newSpaceWith(path, raw)
	writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), testsupport.NewQueue(), testsupport.NewWorkers(t))
	testsupport.CreateText(t, writer, extract.Request{Path: path})
	return space, raw
}

func TestTheTextLayerOfAFileIsAVersionMadeFromTheFile(t *testing.T) {
	space, raw := writeLayerOf(t, "books/tiny.pdf", "tiny.pdf")

	hash := domain.HashContent(raw)
	want := host.TextPut{Path: "books/tiny.pdf", Key: "layer", Kind: "page-text", InputHash: hash, InputSize: int64(len(raw))}
	puts := space.Texts.ListPuts()
	if len(puts) != 1 {
		t.Fatalf("the versions are %+v, want one", puts)
	}
	want.Segments = puts[0].Segments
	if !reflect.DeepEqual(puts[0], want) {
		t.Errorf("the version is %+v, want %+v", puts[0], want)
	}
	text := testsupport.ReadPutText(t, space, "books/tiny.pdf")
	if want := "Alpha beta gamma\nDelta epsilon zeta\n"; text.Text != want {
		t.Errorf("text %q, want %q", text.Text, want)
	}
	if got := text.GetSelector(strings.Index(text.Text, "epsilon")); !strings.HasPrefix(string(got), `{"page":2,`) {
		t.Errorf("epsilon has selector %s, want page 2", got)
	}
}

func TestARunOfTheLayerIsLitOverTheWordsItCovers(t *testing.T) {
	space, _ := writeLayerOf(t, "tiny.pdf", "tiny.pdf")
	text := testsupport.ReadPutText(t, space, "tiny.pdf")

	from := strings.Index(text.Text, "Delta")
	boxes := textlayer.GetBoxes(text, pdf.ByteRange{Start: from, End: from + len("Delta epsilon")})

	if len(boxes) != 2 {
		t.Fatalf("%d boxes, want one a word of the two: %+v", len(boxes), boxes)
	}
	for _, box := range boxes {
		if box.Page != 1 {
			t.Errorf("a box on page %d, want 1", box.Page)
		}
		if box.MaxX <= box.MinX || box.MaxY <= box.MinY {
			t.Errorf("box %+v covers nothing", box.Rect)
		}
	}
}

func TestTheOutlineOpensTheSectionsOfTheLayer(t *testing.T) {
	space, raw := writeLayerOf(t, "outline.pdf", "outline.pdf")
	book, err := testsupport.NewWorkers(t).Read(raw)
	if err != nil {
		t.Fatal(err)
	}

	sections := testsupport.ReadPutText(t, space, "outline.pdf").GetHeadings()

	if len(sections) != len(book.Parts) {
		t.Fatalf("%d sections, want the %d the outline names", len(sections), len(book.Parts))
	}
	for i, part := range book.Parts {
		if sections[i].Title != part.Title || sections[i].Offset != part.Offset {
			t.Errorf("section %d is %q at %d, want %q at %d", i, sections[i].Title, sections[i].Offset, part.Title, part.Offset)
		}
	}
}

func TestAFileWithNoTextLayerGetsNoVersion(t *testing.T) {
	for name, raw := range map[string][]byte{
		"scan.pdf":      testsupport.ReadFixture(t, "scan.pdf"),
		"corrupted.pdf": []byte("INVALID_PDF_HEADER"),
	} {
		t.Run(name, func(t *testing.T) {
			space, queue := newSpaceWith(name, raw), testsupport.NewQueue()
			writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), queue, testsupport.NewWorkers(t))

			testsupport.CreateText(t, writer, extract.Request{Path: name})

			if puts := space.Texts.ListPuts(); len(puts) != 0 {
				t.Errorf("versions %v, want none", puts)
			}
			if tasks := queue.ListTasks(); len(tasks) != 0 {
				t.Errorf("tasks %v, want none", tasks)
			}
		})
	}
}

func TestTheTextLayerIsRecordedInTheVaultTheRequestNames(t *testing.T) {
	physics, chemistry := testsupport.NewSpace("Physics"), testsupport.NewSpace("Chemistry")
	chemistry.Vault.SetFile("tiny.pdf", []byte("Alpha"))
	spaces := testsupport.NewSpaces(physics, chemistry)
	writer := testsupport.NewWriter(t, spaces, testsupport.NewQueue(), newStubEngine())

	testsupport.CreateText(t, writer, extract.Request{Vault: "Chemistry", Path: "tiny.pdf"})

	if asked := spaces.TakeAskedIDs(); !slices.Equal(slices.Compact(asked), []domain.VaultID{"Chemistry"}) {
		t.Errorf("the writer asked for the vaults %q, want Chemistry only", asked)
	}
	if text := testsupport.ReadPutText(t, chemistry, "tiny.pdf"); text.Text != "Alpha" {
		t.Errorf("the text in Chemistry is %q, want Alpha", text.Text)
	}
}

func TestCreateTextKeepsTheVaultActiveOnEntry(t *testing.T) {
	atlas, botany := testsupport.NewSpace("Atlas"), testsupport.NewSpace("Botany")
	atlas.Vault.SetFile("books/tiny.pdf", []byte("Alpha"))
	botany.Vault.SetFile("books/tiny.pdf", []byte("Alpha"))
	spaces, queue := testsupport.NewSpaces(atlas, botany), testsupport.NewQueue()
	writer := testsupport.NewWriter(t, spaces, queue, newStubEngine())
	release := queue.Hold()

	if err := writer.CreateText(t.Context(), extract.Request{Path: "books/tiny.pdf"}); err != nil {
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
	writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), queue, newStubEngine())

	err := writer.CreateText(t.Context(), extract.Request{Path: "a.pdf"})
	writer.Wait()

	if works, _ := queue.ListWorks(); err == nil || err.Error() != "get the shown vault: "+host.ErrNoVault.Error() || len(works) != 0 {
		t.Errorf("CreateText = %v with the works %+v, want the failure to get the vault and no work", err, works)
	}
}

func TestCreateTextWritesTheLayerInATurnOfTheQueue(t *testing.T) {
	space, queue := newSpaceWith("books/tiny.pdf", []byte("Alpha")), testsupport.NewQueue()
	writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), queue, newStubEngine())
	release := queue.Hold()

	if err := writer.CreateText(t.Context(), extract.Request{Path: "books/tiny.pdf"}); err != nil {
		t.Fatalf("CreateText: %v", err)
	}
	if reads := space.Vault.ListReads(); len(reads) != 0 {
		t.Fatalf("%v were read while the queue is held, want none", reads)
	}
	release()
	writer.Wait()

	if puts := space.Texts.ListPuts(); len(puts) != 1 {
		t.Errorf("versions %v after the turn, want the text layer", puts)
	}
	works, releases := queue.ListWorks()
	if len(works) != 1 || works[0].IsUserStarted || releases != 1 {
		t.Errorf("the works are %+v with %d turns released, want one background work and its turn released", works, releases)
	}
	task := host.Task{ID: "text:books/tiny.pdf", Title: "task.readText", Params: map[string]string{"file": "tiny.pdf"}, Detail: "books/tiny.pdf", Unit: host.UnitThings}
	if reports := queue.ListReports(); !reflect.DeepEqual(reports, []host.Task{task}) {
		t.Errorf("the reports are %+v, want %+v", reports, task)
	}
	if tasks := queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("tasks %v after the layer was written, want none", tasks)
	}
}

func TestTheWriterIgnoresARepeatedAndALateRequest(t *testing.T) {
	synctest.Test(t, checkRepeatedAndLateRequests)
}

func checkRepeatedAndLateRequests(t *testing.T) {
	space, queue := newSpaceWith("tiny.pdf", []byte("Alpha")), testsupport.NewQueue()
	engine := newStubEngine()
	writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), queue, engine)
	request := extract.Request{Path: "tiny.pdf"}
	release := queue.Hold()

	for range 2 {
		if err := writer.CreateText(t.Context(), request); err != nil {
			t.Fatal(err)
		}
	}
	release()
	writer.Wait()
	if puts := space.Texts.ListPuts(); len(puts) != 1 {
		t.Errorf("a request repeated while its layer is written made the versions %+v, want one", puts)
	}

	writer.Close()
	testsupport.CreateText(t, writer, request)
	if puts := space.Texts.ListPuts(); len(puts) != 1 {
		t.Errorf("a request after Close made the versions %+v, want the one of before", puts)
	}
}

func TestCloseStopsAWaitingLayerWithNoFailedTask(t *testing.T) {
	synctest.Test(t, checkCloseStopsWaitingLayer)
}

func checkCloseStopsWaitingLayer(t *testing.T) {
	space, queue := newSpaceWith("tiny.pdf", []byte("Alpha")), testsupport.NewQueue()
	writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), queue, newStubEngine())
	queue.Hold()
	if err := writer.CreateText(t.Context(), extract.Request{Path: "tiny.pdf"}); err != nil {
		t.Fatal(err)
	}

	synctest.Wait()
	writer.Close()

	if puts, tasks := space.Texts.ListPuts(), queue.ListTasks(); len(puts) != 0 || len(tasks) != 0 {
		t.Errorf("Close made the versions %+v and the tasks %+v, want none", puts, tasks)
	}
}

func TestAChangedFileIsReadAgainAndAnUnchangedOneIsNot(t *testing.T) {
	space, engine := newSpaceWith("a.pdf", []byte("Alpha")), newStubEngine()
	writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), testsupport.NewQueue(), engine)

	testsupport.CreateText(t, writer, extract.Request{Path: "a.pdf"})
	testsupport.CreateText(t, writer, extract.Request{Path: "a.pdf"})
	space.Vault.SetFile("a.pdf", []byte("Beta"))
	testsupport.CreateText(t, writer, extract.Request{Path: "a.pdf"})

	if contents := engine.listContents(); !slices.Equal(contents, []string{"Alpha", "Beta"}) {
		t.Errorf("the engine read %q, want each content once", contents)
	}
	if text := testsupport.ReadPutText(t, space, "a.pdf"); text.Text != "Beta" {
		t.Errorf("the text of the changed file is %q, want Beta", text.Text)
	}
}
