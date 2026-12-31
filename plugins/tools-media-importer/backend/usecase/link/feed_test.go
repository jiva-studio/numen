package link_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/link"
)

const (
	linkNote  = "---\ntype: link\nurl: " + articleAddress + "\n---\n"
	videoNote = "---\ntype: link\nurl: " + videoAddress + "\n---\n"
	millNote  = "links/mill.md"
)

func getCursorAt(seq int64) host.FileChangeCursor {
	return host.FileChangeCursor{FeedID: "feed", Seq: seq}
}

func newAutomaticWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.isTextAutomatic.Store(true)
	w.feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{IsReset: true, Next: getCursorAt(1)})
	return w
}

func (w *world) setChange(seq int64, event string, paths ...string) {
	changes := make([]host.FileChange, 0, len(paths))
	for _, path := range paths {
		changes = append(changes, host.FileChange{Path: path, Event: event, Seq: seq + 1})
	}
	w.feed.SetPage(getCursorAt(seq), host.FileChangePage{Changes: changes, Next: getCursorAt(seq + 1)})
}

func (w *world) fetchMissingTexts(t *testing.T) {
	t.Helper()
	if err := w.links.FetchMissingTexts(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (w *world) listPutPaths() []string {
	var paths []string
	for _, put := range w.texts.ListPuts() {
		paths = append(paths, put.Path)
	}
	return paths
}

func TestALinkNoteAddedToTheVaultGetsItsTextOnce(t *testing.T) {
	w := newAutomaticWorld(t)
	w.fetchMissingTexts(t)
	w.vault.WriteFile(millNote, linkNote)
	w.vault.WriteFile("notes/plain.md", "---\ntype: deck\nurl: "+videoAddress+"\n---\n")
	w.setChange(1, host.EventFileAdded, "", millNote, "notes/plain.md", "notes/gone.md", millNote)

	w.fetchMissingTexts(t)
	w.fetchMissingTexts(t)

	if got := w.sites.texts.Load(); got != 1 {
		t.Errorf("the text was fetched %d times, want once", got)
	}
	if got := w.listPutPaths(); !slices.Equal(got, []string{millNote}) {
		t.Errorf("the versions put are of %v, want %s", got, millNote)
	}
}

func TestTheFeedIsAskedForTheNotesAddedAndTheFrontmatterChanged(t *testing.T) {
	w := newAutomaticWorld(t)

	w.fetchMissingTexts(t)

	want := []string{host.EventFileAdded, host.EventNoteFrontmatterChanged}
	for _, query := range w.feed.ListQueries() {
		if !slices.Equal(query.Events, want) {
			t.Errorf("the feed was asked for %v, want %v", query.Events, want)
		}
	}
}

func TestTheFirstRunFetchesTheTextOfEveryLinkNote(t *testing.T) {
	w := newAutomaticWorld(t)
	w.vault.WriteFile(millNote, linkNote)
	w.vault.WriteFile("links/video.md", videoNote)

	w.fetchMissingTexts(t)

	if got := w.listPutPaths(); !slices.Equal(got, []string{millNote, "links/video.md"}) {
		t.Errorf("the versions put are of %v, want both link notes", got)
	}
}

func TestABatchReadTwiceFetchesNothingMore(t *testing.T) {
	w := newAutomaticWorld(t)
	w.fetchMissingTexts(t)
	before, err := w.store.Read(t.Context(), link.CursorFile)
	if err != nil {
		t.Fatal(err)
	}
	w.vault.WriteFile(millNote, linkNote)
	w.setChange(1, host.EventFileAdded, millNote)
	w.fetchMissingTexts(t)

	if err := w.store.Write(t.Context(), link.CursorFile, before); err != nil {
		t.Fatal(err)
	}
	w.fetchMissingTexts(t)

	if got := w.sites.texts.Load(); got != 1 {
		t.Errorf("the text was fetched %d times, want once", got)
	}
}

func TestARestartReadsOnlyTheChangesSinceTheCursor(t *testing.T) {
	w := newAutomaticWorld(t)
	w.vault.WriteFile(millNote, linkNote)
	w.fetchMissingTexts(t)
	w.texts.RemoveVersions(millNote)
	w.vault.WriteFile("links/video.md", videoNote)
	w.setChange(1, host.EventFileAdded, "links/video.md")

	if err := w.openLinks(t).FetchMissingTexts(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := w.listPutPaths(); !slices.Equal(got, []string{"links/video.md"}) {
		t.Errorf("the versions put after the restart are of %v, want links/video.md", got)
	}
}

func TestAResetFetchesOnlyTheMissingTexts(t *testing.T) {
	w := newAutomaticWorld(t)
	w.vault.WriteFile(millNote, linkNote)
	w.fetchMissingTexts(t)
	w.vault.WriteFile("links/video.md", videoNote)
	w.feed.SetPage(getCursorAt(1), host.FileChangePage{IsReset: true, Next: getCursorAt(5)})

	w.fetchMissingTexts(t)

	if got := w.listPutPaths(); !slices.Equal(got, []string{millNote, "links/video.md"}) {
		t.Errorf("the versions put are of %v, want one of each link note", got)
	}
}

func TestAChangedAddressIsFetchedAgain(t *testing.T) {
	w := newAutomaticWorld(t)
	w.vault.WriteFile(millNote, linkNote)
	w.fetchMissingTexts(t)

	w.vault.WriteFile(millNote, videoNote)
	w.setChange(1, host.EventNoteFrontmatterChanged, millNote)
	w.fetchMissingTexts(t)

	puts := w.texts.ListPuts()
	if len(puts) != 2 || puts[1].SourceProperty.Value != videoAddress {
		t.Errorf("the versions put are %+v, want a second one of %s", puts, videoAddress)
	}
}

func TestNothingIsFetchedWhileTheSettingIsOff(t *testing.T) {
	w := newAutomaticWorld(t)
	w.isTextAutomatic.Store(false)
	w.vault.WriteFile(millNote, linkNote)

	w.fetchMissingTexts(t)

	if got := w.sites.texts.Load(); got != 0 {
		t.Errorf("the text was fetched %d times with the setting off", got)
	}
	if _, err := w.store.Read(t.Context(), link.CursorFile); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("the cursor moved with the setting off: %v", err)
	}
	w.isTextAutomatic.Store(true)
	w.fetchMissingTexts(t)
	if got := w.listPutPaths(); !slices.Equal(got, []string{millNote}) {
		t.Errorf("after the setting is on the versions put are of %v, want %s", got, millNote)
	}
}

func TestMissingTextsKeepsTheCursorOnAHostError(t *testing.T) {
	failure := errors.New("the host is down")
	for _, call := range []string{"GetVault", "ListPathsOfType", "Read", "ListVersions"} {
		t.Run(call, func(t *testing.T) {
			w := newAutomaticWorld(t)
			w.vault.WriteFile(millNote, linkNote)
			if call == "ListVersions" {
				w.texts.SetError(call, failure)
			} else {
				w.vault.SetError(call, failure)
			}
			if err := w.links.FetchMissingTexts(t.Context()); !errors.Is(err, failure) {
				t.Errorf("FetchMissingTexts = %v, want the host error", err)
			}
			if _, err := w.store.Read(t.Context(), link.CursorFile); !errors.Is(err, host.ErrNotExist) {
				t.Errorf("the cursor moved after the error: %v", err)
			}
			if len(w.texts.ListPuts()) != 0 {
				t.Error("a text was saved after the error")
			}
		})
	}
}

func TestMissingTextsSkipsAVaultThatIsNotShown(t *testing.T) {
	w := newAutomaticWorld(t)
	w.vault.SetError("GetVault", host.ErrNoVault)
	w.fetchMissingTexts(t)
	if queries := w.feed.ListQueries(); len(queries) != 0 {
		t.Errorf("asked for changes with no shown vault: %v", queries)
	}
}

func TestTheTextFromAnotherPluginDoesNotReplaceTheArticle(t *testing.T) {
	w := newAutomaticWorld(t)
	w.vault.WriteFile(millNote, linkNote)
	other := w.spaces.Get("Mills")
	other.Texts = testsupport.NewTexts("another.plugin")
	_, err := other.Texts.PutVersion(t.Context(), host.TextPut{
		Path: millNote, Key: "other", SourceProperty: domain.TextSourceProperty{Key: "url", Value: articleAddress},
	})
	if err != nil {
		t.Fatal(err)
	}
	w.fetchMissingTexts(t)
	if got := w.sites.texts.Load(); got != 1 {
		t.Errorf("fetched %d articles, want one despite the other plugin's text", got)
	}
}

func TestAStartWithReviewFetchesEveryMissingTextInTheBackground(t *testing.T) {
	w := newAutomaticWorld(t)
	w.vault.WriteFile(millNote, linkNote)
	w.fetchMissingTexts(t)
	w.texts.RemoveVersions(millNote)

	w.links.StartMissingTextFetch(t.Context(), false)
	w.links.StartMissingTextFetch(t.Context(), true)
	w.queue.WaitForEnd(t, "text:Mills:"+millNote)
	w.queue.WaitForEnd(t, "text:Mills:"+millNote)
	w.links.Close()

	if got := w.listPutPaths(); !slices.Equal(got, []string{millNote}) {
		t.Errorf("after a review the versions put are of %v, want %s", got, millNote)
	}
}
