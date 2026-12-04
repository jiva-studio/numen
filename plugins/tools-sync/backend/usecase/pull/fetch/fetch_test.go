package fetch_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/fetch"
)

func newFetcher(w *pulltest.World) *fetch.Fetcher {
	return fetch.New(w.Blobs, w.Opener, w.Downloads, w.Local, pulltest.Vault, w.Remote)
}

func TestPrepare_ReadsASmallNoteWhole(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "a.md", []byte("abc"))

	body, err := newFetcher(w).Prepare(t.Context(), rev, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := body(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if string(w.Files.Created["a.md"]) != "abc" || len(w.Downloads.Inputs) != 0 {
		t.Errorf("created = %q, downloads = %d", w.Files.Created["a.md"], len(w.Downloads.Inputs))
	}
}

func TestPrepare_MapsTheErrorsOfTheBlob(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "a.md", []byte("abc"))
	fetcher := newFetcher(w)

	serverErr := errors.New("server 500")
	w.Blobs.Err = serverErr
	if _, err := fetcher.Prepare(t.Context(), rev, meta); !errors.Is(err, serverErr) || errors.Is(err, note.ErrNoBlob) {
		t.Errorf("Prepare(500) = %v, want the raw error", err)
	}

	w.Blobs.Err = nil
	delete(w.Blobs.Bodies, string(rev.Revision.BlobID))
	if _, err := fetcher.Prepare(t.Context(), rev, meta); !errors.Is(err, note.ErrNoBlob) {
		t.Errorf("Prepare(no blob) = %v, want ErrBlobMissing", err)
	}

	w.Blobs.Bodies[string(rev.Revision.BlobID)] = []byte("abc")
	w.Opener.Err = errors.New("bad cipher")
	if _, err := fetcher.Prepare(t.Context(), rev, meta); !errors.Is(err, note.ErrCorruptBlob) {
		t.Errorf("Prepare(opener err) = %v, want ErrCorruptBlob", err)
	}
}

func TestPrepare_StagesAnyOtherFileAndPlacesIt(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(2), 1, "img.png", []byte("png"))
	meta.Kind = note.KindBinary

	body, err := newFetcher(w).Prepare(t.Context(), rev, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := body(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if len(w.Downloads.Inputs) != 1 || len(w.Transfers.Placed) != 1 || w.Transfers.Placed[0] != "img.png" {
		t.Errorf("downloads = %d placed = %v", len(w.Downloads.Inputs), w.Transfers.Placed)
	}
}
