package link_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/link"
)

func (w *world) importURL(t *testing.T, req link.ImportRequest) link.ImportResult {
	t.Helper()
	res, err := w.links.ImportURL(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestImportURLReturnsTheTextAndTheTaskOfTheDownload(t *testing.T) {
	w := newWorld(t)

	res := w.importURL(t, link.ImportRequest{Folder: "inbox", URL: videoAddress, ShouldDownloadVideo: true})

	want := link.ImportResult{
		Path: res.Path, Producer: "captions", Bytes: len("The tide comes in.\nThe wheel turns.\n"), HasText: true,
		DownloadTaskID: "copy:Mills:" + res.Path,
	}
	if res != want || !strings.HasPrefix(res.Path, "inbox/") {
		t.Errorf("ImportURL = %+v, want %+v in inbox", res, want)
	}
	w.queue.WaitForEnd(t, res.DownloadTaskID)
	if copies := w.listCopies(t); len(copies) != 1 {
		t.Errorf("the store holds copies %v, want one", copies)
	}
}

func TestImportURLWithoutTheDownloadStartsNone(t *testing.T) {
	w := newWorld(t)

	res := w.importURL(t, link.ImportRequest{URL: videoAddress})
	w.links.Close()

	if res.DownloadTaskID != "" || res.DownloadError != "" || len(w.sites.media) != 0 {
		t.Errorf("ImportURL = %+v and asked the site for %v, want no download", res, w.sites.media)
	}
}

func TestImportURLReturnsBeforeTheDownloadEnds(t *testing.T) {
	w := newWorld(t)
	w.sites.started, w.sites.gate = make(chan struct{}), make(chan struct{})

	res := w.importURL(t, link.ImportRequest{URL: videoAddress, ShouldDownloadVideo: true})

	<-w.sites.started
	if copies := w.listCopies(t); len(copies) != 0 {
		t.Errorf("the store holds copies %v before the download ended", copies)
	}
	close(w.sites.gate)
	w.queue.WaitForEnd(t, res.DownloadTaskID)
	if copies := w.listCopies(t); len(copies) != 1 {
		t.Errorf("the store holds copies %v, want one", copies)
	}
}

func TestImportURLFailsForAnAddressThatIsNotHTTPAndCreatesNoNote(t *testing.T) {
	w := newWorld(t)

	for _, raw := range []string{"not-a-url", "ftp://tides.example/archive", "tides.example/articles"} {
		if res, err := w.links.ImportURL(t.Context(), link.ImportRequest{URL: raw}); err == nil {
			t.Errorf("ImportURL(%q) = %+v, want an error", raw, res)
		}
	}
	if paths := w.vault.ListPaths(); len(paths) != 0 {
		t.Errorf("the vault has the notes %v, want none", paths)
	}
}

func TestImportURLReportsWhyNoDownloadStarted(t *testing.T) {
	w := newWorld(t)

	res := w.importURL(t, link.ImportRequest{URL: articleAddress, ShouldDownloadVideo: true})

	want := link.ImportResult{
		Path: res.Path, Title: "Tidal Mills", Producer: "article", Bytes: len("A tidal mill stored seawater behind a sluice gate."),
		HasText: true, DownloadError: link.ErrNotCopyable.Error(),
	}
	if res != want {
		t.Errorf("ImportURL = %+v, want %+v", res, want)
	}
}

func TestImportURLWhoseFetchFailsKeepsTheNoteAndDownloadsTheVideo(t *testing.T) {
	w := newWorld(t)
	w.sites.textErr = errors.New("the captions endpoint returned 429 Too Many Requests")

	res := w.importURL(t, link.ImportRequest{URL: videoAddress, ShouldDownloadVideo: true})

	want := link.ImportResult{Path: res.Path, Error: w.sites.textErr.Error(), DownloadTaskID: "copy:Mills:" + res.Path}
	if res != want {
		t.Errorf("ImportURL = %+v, want %+v", res, want)
	}
	if paths := w.vault.ListPaths(); !slices.Equal(paths, []string{res.Path}) {
		t.Errorf("the vault has the notes %v, want %s", paths, res.Path)
	}
	w.queue.WaitForEnd(t, res.DownloadTaskID)
	if copies := w.listCopies(t); len(copies) != 1 {
		t.Errorf("the store holds copies %v, want one", copies)
	}
}

func TestImportURLAgainFetchesTheTextOfTheNoteTheAddressHas(t *testing.T) {
	w := newWorld(t)
	first := w.importURL(t, link.ImportRequest{Folder: "sources", URL: articleAddress})
	before, _ := w.vault.ReadContent(first.Path)

	for _, folder := range []string{"sources", "archive"} {
		w.sites.prose = "The mill pond was dredged for " + folder + "."
		again := w.importURL(t, link.ImportRequest{Folder: folder, URL: articleAddress})

		want := first
		want.Bytes = len(w.sites.prose)
		if again != want {
			t.Errorf("the import into %s = %+v, want %+v", folder, again, want)
		}
	}
	if after, _ := w.vault.ReadContent(first.Path); after != before {
		t.Errorf("the note reads %q, want it unchanged as %q", after, before)
	}
	if paths := w.vault.ListPaths(); !slices.Equal(paths, []string{first.Path}) {
		t.Errorf("the vault has the notes %v, want %s alone", paths, first.Path)
	}
}

func TestImportURLAgainWithNoTextFetchedReportsTheTextTheNoteHas(t *testing.T) {
	for name, one := range map[string]struct {
		textErr error
		want    string
	}{
		"a fetch that fails":                {errors.New("the site is down"), "the site is down"},
		"an address that publishes no text": {fetch.ErrNothingDownloaded, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			want := w.importURL(t, link.ImportRequest{URL: articleAddress})
			w.sites.textErr = one.textErr

			again := w.importURL(t, link.ImportRequest{URL: articleAddress})

			want.Error = one.want
			if again != want {
				t.Errorf("the second import = %+v, want %+v", again, want)
			}
		})
	}
}

func TestTheWorkOnALinkAsksTheHostForItsVaultOnly(t *testing.T) {
	w := newWorld(t, "Chemistry")
	inMills := w.importURL(t, link.ImportRequest{Vault: "Mills", URL: articleAddress})
	w.spaces.TakeAskedIDs()

	res := w.importURL(t, link.ImportRequest{Vault: "Chemistry", URL: videoAddress, ShouldDownloadVideo: true})
	if want := "copy:Chemistry:" + res.Path; res.DownloadTaskID != want {
		t.Fatalf("the task of the download is %q, want %q", res.DownloadTaskID, want)
	}
	w.queue.WaitForEnd(t, res.DownloadTaskID)
	w.links.Close()

	for _, id := range w.spaces.TakeAskedIDs() {
		if id != "Chemistry" {
			t.Errorf("the import into Chemistry asked for the vault %q", id)
		}
	}
	chemistry := w.spaces.Get("Chemistry")
	if puts := chemistry.Texts.ListPuts(); len(puts) != 1 || puts[0].Path != res.Path {
		t.Errorf("Chemistry has the versions %+v, want one of %s", puts, res.Path)
	}
	if paths := w.vault.ListPaths(); !slices.Equal(paths, []string{inMills.Path}) {
		t.Errorf("Mills has the notes %v, want %s alone", paths, inMills.Path)
	}
}

func TestADownloadOfALinkOfTheShownVaultAsksForThatVaultByID(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, videoAddress)
	w.spaces.TakeAskedIDs()

	if _, _, err := w.links.StartMediaCopy(t.Context(), made, fetch.MediaVideo); err != nil {
		t.Fatal(err)
	}
	w.queue.WaitForEnd(t, link.GetCopyTaskID("Mills", made.Path))
	w.links.Close()
	if err := w.links.DeleteCopy(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	if err := w.links.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}

	asked := w.spaces.TakeAskedIDs()
	if len(asked) == 0 || slices.ContainsFunc(asked, func(id domain.VaultID) bool { return id != "Mills" }) {
		t.Errorf("the vaults asked for are %q, want Mills alone", asked)
	}
}

func TestCreateLinksReturnsEachNoteOnceAndTheAddressesThatFailed(t *testing.T) {
	w := newWorld(t)

	paths, failed := w.links.CreateLinks(t.Context(), "links", []string{"not-a-url", articleAddress, articleAddress})
	if len(paths) != 1 || len(failed) != 0 {
		t.Fatalf("CreateLinks = %v and failed %v, want one path", paths, failed)
	}
	w.queue.WaitForEnd(t, "text:Mills:"+paths[0])
	again, failed := w.links.CreateLinks(t.Context(), "links", []string{articleAddress})
	if !slices.Equal(again, paths) || len(failed) != 0 {
		t.Errorf("the second CreateLinks = %v and failed %v, want %v", again, failed, paths)
	}
	w.links.Close()
	if count := w.sites.texts.Load(); count != 1 {
		t.Errorf("the address was asked %d times, want once", count)
	}

	w.vault.SetError("ListPathsOfType", errors.New("the index is away"))
	paths, failed = w.links.CreateLinks(t.Context(), "links", []string{videoAddress})
	if len(paths) != 0 || !slices.Equal(failed, []string{videoAddress}) {
		t.Errorf("CreateLinks with the index away = %v and failed %v", paths, failed)
	}
}

func TestCreateLinksContinuesAfterAFailedAddress(t *testing.T) {
	w := newWorld(t)
	name, _, err := domain.CreateFilename(articleAddress)
	if err != nil {
		t.Fatal(err)
	}
	w.vault.SetError("Create links/"+name+".md", errors.New("the disk is full"))
	paths, failed := w.links.CreateLinks(t.Context(), "links", []string{articleAddress, videoAddress})
	w.links.Close()
	if len(paths) != 1 || !slices.Equal(failed, []string{articleAddress}) {
		t.Errorf("paths = %v, failures = %v, want one video and the failed article", paths, failed)
	}
}

func TestImportURLReportsAnErrorReadingTheArticle(t *testing.T) {
	w := newWorld(t)
	w.texts.SetError("ReadText", errors.New("the text is unavailable"))
	res := w.importURL(t, link.ImportRequest{URL: articleAddress})
	if res.Error != "the text is unavailable" || res.HasText || res.Path == "" {
		t.Errorf("ImportURL = %+v, want a retained note and the read failure", res)
	}
}
