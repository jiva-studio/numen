package page_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/page"
)

func newReader(w *pulltest.World) *page.Reader {
	return page.New(w.Revisions, w.Format, w.State, page.Parts{Vault: pulltest.Vault, Remote: w.Remote, Link: w.Link, Progress: w.Progress})
}

func TestFetch_KeepsAHigherPositionAnotherPassSaved(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Link.HighSeq = 3
	w.State.Link.HighSeq = 12
	w.Revisions.Pages = []note.RevisionPage{{HeadSeq: 8, NextSeq: 8}}

	if _, err := newReader(w).Fetch(t.Context(), 0); err != nil {
		t.Fatalf("Fetch() err = %v", err)
	}
	if w.State.Link.HighSeq != 12 || w.Link.HighSeq != 8 {
		t.Errorf("saved HighSeq = %d, held HighSeq = %d, want 12 and 8", w.State.Link.HighSeq, w.Link.HighSeq)
	}
}

func TestFetch_RaisesNothingWhenTheServerChanged(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Link.RestoreEpochID = []byte("epoch-1")
	w.Revisions.Pages = []note.RevisionPage{{RestoreEpochID: []byte("epoch-2"), HeadSeq: 99, NextSeq: 99}}

	if _, err := newReader(w).Fetch(t.Context(), 0); err != nil {
		t.Fatalf("Fetch() err = %v", err)
	}
	if w.Progress.GetResult().Verdict != restore.Changed || w.State.UpdateLinkCalls != 0 || w.Link.HighSeq != 0 {
		t.Errorf("verdict = %v, link updates = %d, HighSeq = %d", w.Progress.GetResult().Verdict, w.State.UpdateLinkCalls, w.Link.HighSeq)
	}
}

func TestCheckNext_ChecksThePageWithTheFormat(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Format.CheckPageErr = note.ErrPageStuck

	err := newReader(w).CheckNext(2, 5, note.RevisionPage{NextSeq: 6, HasMore: true})
	if !errors.Is(err, note.ErrPageStuck) {
		t.Fatalf("CheckNext() = %v, want ErrPageStuck", err)
	}
	if len(w.Format.PageChecks) != 1 || w.Format.PageChecks[0] != (pulltest.PageCheck{Pages: 2, Since: 5, Next: 6, HasMore: true}) {
		t.Errorf("checks = %+v", w.Format.PageChecks)
	}
}
