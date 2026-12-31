package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

func TestFilesChangedBeforeMountIsIgnored(t *testing.T) {
	if err := NewApp().HandleEvent(t.Context(), "onFilesChanged:Mills"); err != nil {
		t.Fatal(err)
	}
}

func TestAFilesChangedEventDownloadsTheMissingCaptionsOfALinkNote(t *testing.T) {
	s := newMockFixture(t)
	const note = "links/mill.md"
	s.mills.Vault.WriteFile(note, "---\ntype: link\nurl: "+videoAddress+"\n---\n")
	s.mills.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{
		Changes: []host.FileChange{{Path: note, Event: host.EventFileAdded, Seq: 1}}, Next: host.FileChangeCursor{FeedID: "feed", Seq: 1},
	})
	app := &App{missingTexts: s.links.missingTexts}

	if err := app.HandleEvent(t.Context(), "onIndexChanged:Mills"); err != nil {
		t.Fatal(err)
	}
	if err := app.HandleEvent(t.Context(), "onFilesChanged:Mills"); err != nil {
		t.Fatal(err)
	}
	s.queue.WaitForEnd(t, "text:Mills:"+note)
	s.work.Close()

	if puts := s.mills.Texts.ListPuts(); len(puts) != 1 || puts[0].Path != note {
		t.Errorf("the versions put are %+v, want one of %s", puts, note)
	}
	if queries := s.mills.Feed.ListQueries(); len(queries) != 1 {
		t.Errorf("the feed was read %d times, want once for the changed files", len(queries))
	}
}
