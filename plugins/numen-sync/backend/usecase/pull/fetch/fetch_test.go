package fetch_test

import (
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/fetch"
)

func newFetcher(w *pulltest.World) *fetch.Fetcher {
	return w.NewFetcher()
}

func TestPrepare_ReadsASmallNoteWhole(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "a.md", []byte("abc"))

	body, err := newFetcher(w).Prepare(t.Context(), rev, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := body(t.Context(), meta.Path, nil); err != nil {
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

func TestPrepare_ReadsASmallPictureWholeAndPlacesIt(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(2), 1, "img.png", []byte("png"))
	meta.Kind = note.KindBinary

	body, err := newFetcher(w).Prepare(t.Context(), rev, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := body(t.Context(), meta.Path, nil); err != nil {
		t.Fatal(err)
	}
	if len(w.Downloads.Inputs) != 0 || string(w.Downloads.Staged[hex.EncodeToString(rev.Revision.FileID)]) != "png" {
		t.Errorf("downloads = %d staged = %q", len(w.Downloads.Inputs), w.Downloads.Staged)
	}
	if len(w.Transfers.Placed) != 1 || w.Transfers.Placed[0] != "img.png" {
		t.Errorf("placed = %v", w.Transfers.Placed)
	}
}

func TestPrepare_StagesAFileOverTheSmallLimitAndPlacesIt(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(2), 1, "lecture.mp3", []byte("mp3"))
	meta.Kind, meta.Size = note.KindBinary, note.SmallFileLimit+1

	body, err := newFetcher(w).Prepare(t.Context(), rev, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := body(t.Context(), meta.Path, nil); err != nil {
		t.Fatal(err)
	}
	if len(w.Downloads.Inputs) != 1 || len(w.Transfers.Placed) != 1 || w.Transfers.Placed[0] != "lecture.mp3" {
		t.Errorf("downloads = %d placed = %v", len(w.Downloads.Inputs), w.Transfers.Placed)
	}
}

func TestStart_CountsTheBytesOfThePageBeforeTheFirstByteArrives(t *testing.T) {
	w := pulltest.NewWorld(t)
	one, oneMeta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "a.md", []byte("first lecture"))
	two, twoMeta := w.MakeRevision(t, 2, pulltest.MakeFileID(2), 1, "b.md", []byte("second"))
	w.Blobs.Err = errors.New("the server does not answer yet")

	fetcher := w.NewFetcher()
	fetcher.Start(t.Context(), []note.Head{{Stored: one, Meta: oneMeta}, {Stored: two, Meta: twoMeta}})
	defer fetcher.Stop()

	if done, total := w.Downloads.Moved, w.Downloads.Pending; done != 0 || total != 19 {
		t.Errorf("progress before the first byte = %d of %d, want 0 of 19", done, total)
	}
}
