package fetch_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/fetch"
)

// countedBlobs counts the reads of the blobs of the server; a read of a blob in gated waits for the end of its fetch.
type countedBlobs struct {
	*pulltest.Blobs
	mu       sync.Mutex
	reads    int
	gated    map[string]bool
	canceled int
}

func (b *countedBlobs) GetBlobPart(ctx context.Context, vault, blobID []byte, from, size int64) ([]byte, error) {
	b.mu.Lock()
	b.reads++
	isGated := b.gated[string(blobID)]
	b.mu.Unlock()
	if isGated {
		<-ctx.Done()
		b.mu.Lock()
		b.canceled++
		b.mu.Unlock()
		return nil, ctx.Err()
	}
	return b.Blobs.GetBlobPart(ctx, vault, blobID, from, size)
}

func (b *countedBlobs) count() (reads, canceled int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.reads, b.canceled
}

// failingStage stages no plain body.
type failingStage struct {
	*pulltest.Downloads
	err error
}

func (d failingStage) StagePlain(context.Context, domain.VaultID, []byte, []byte) (string, error) {
	return "", d.err
}

func newCountedFetcher(t *testing.T, w *pulltest.World) (*fetch.Fetcher, *countedBlobs) {
	t.Helper()
	blobs := &countedBlobs{Blobs: w.Blobs, gated: map[string]bool{}}
	fetcher := fetch.New(fetch.Deps{Blobs: blobs, Opener: w.Opener, Downloads: w.Downloads, Files: w.Local, Addresses: w.Blobs}, pulltest.Vault, w.Remote)
	t.Cleanup(fetcher.Stop)
	return fetcher, blobs
}

func write(t *testing.T, body transfer.Body, filePath string) {
	t.Helper()
	if body == nil {
		t.Fatal("body = nil, want one")
	}
	if err := body(t.Context(), filePath, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPrepare_ReturnsTheBodyStartFetched(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := pulltest.NewWorld(t)
		rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Lecture.md", []byte("first lecture"))
		fetcher, blobs := newCountedFetcher(t, w)

		fetcher.Start(t.Context(), []note.Head{{Stored: rev, Meta: meta}})
		synctest.Wait()
		body, err := fetcher.Prepare(t.Context(), rev, meta)

		if err != nil {
			t.Fatal(err)
		}
		write(t, body, meta.Path)
		if reads, _ := blobs.count(); reads != 1 {
			t.Errorf("blob reads = %d, want 1", reads)
		}
		if w.Downloads.Moved != 13 || string(w.Files.Created["Lecture.md"]) != "first lecture" {
			t.Errorf("moved = %d, created = %q, want 13 bytes of the lecture", w.Downloads.Moved, w.Files.Created["Lecture.md"])
		}
	})
}

func TestPrepare_ReadsAHeadStartDidNotFetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := pulltest.NewWorld(t)
		first, firstMeta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Lecture.md", []byte("first lecture"))
		second, secondMeta := w.MakeRevision(t, 2, pulltest.MakeFileID(2), 1, "Notes.md", []byte("notes"))
		fetcher, _ := newCountedFetcher(t, w)

		fetcher.Start(t.Context(), []note.Head{{Stored: first, Meta: firstMeta}})
		body, err := fetcher.Prepare(t.Context(), second, secondMeta)

		if err != nil {
			t.Fatal(err)
		}
		write(t, body, secondMeta.Path)
		if string(w.Files.Created["Notes.md"]) != "notes" {
			t.Errorf("created = %q, want the notes", w.Files.Created["Notes.md"])
		}
	})
}

func TestPrepare_ReadsAgainAHeadDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := pulltest.NewWorld(t)
		rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Lecture.md", []byte("first lecture"))
		fetcher, blobs := newCountedFetcher(t, w)
		fetcher.Start(t.Context(), []note.Head{{Stored: rev, Meta: meta}})
		synctest.Wait()

		fetcher.Drop(rev)
		body, err := fetcher.Prepare(t.Context(), rev, meta)

		if err != nil {
			t.Fatal(err)
		}
		write(t, body, meta.Path)
		if reads, _ := blobs.count(); reads != 2 {
			t.Errorf("blob reads = %d, want 2", reads)
		}
	})
}

func TestPrepare_ReadsAgainAfterTheStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := pulltest.NewWorld(t)
		rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Lecture.md", []byte("first lecture"))
		fetcher, blobs := newCountedFetcher(t, w)
		fetcher.Start(t.Context(), []note.Head{{Stored: rev, Meta: meta}})
		synctest.Wait()

		fetcher.Stop()
		body, err := fetcher.Prepare(t.Context(), rev, meta)

		if err != nil {
			t.Fatal(err)
		}
		write(t, body, meta.Path)
		if reads, _ := blobs.count(); reads != 2 {
			t.Errorf("blob reads = %d, want 2", reads)
		}
	})
}

func TestStart_EndsTheFetchesOfTheStartBefore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := pulltest.NewWorld(t)
		first, firstMeta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Lecture.md", []byte("first lecture"))
		second, secondMeta := w.MakeRevision(t, 2, pulltest.MakeFileID(2), 1, "Notes.md", []byte("notes"))
		fetcher, blobs := newCountedFetcher(t, w)
		blobs.gated[string(first.Revision.BlobID)] = true
		fetcher.Start(t.Context(), []note.Head{{Stored: first, Meta: firstMeta}})
		synctest.Wait()

		fetcher.Start(t.Context(), []note.Head{{Stored: second, Meta: secondMeta}})

		if _, canceled := blobs.count(); canceled != 1 {
			t.Errorf("fetches of the first start ended = %d, want 1", canceled)
		}
	})
}

func TestPrepare_ReadsANoteOfTheSmallLimitWhole(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Book.md", []byte("book"))
	meta.Size = note.SmallFileLimit

	if _, err := w.NewFetcher().Prepare(t.Context(), rev, meta); err != nil {
		t.Fatal(err)
	}
	if len(w.Downloads.Inputs) != 0 {
		t.Errorf("downloads = %d, want none", len(w.Downloads.Inputs))
	}
}

func TestPrepare_ReturnsTheErrorOfTheDownload(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(2), 1, "Lecture.mp3", []byte("mp3"))
	meta.Kind, meta.Size = note.KindBinary, note.SmallFileLimit+1
	full := errors.New("the disk is full")
	w.Downloads.ExecuteErr = full

	if body, err := w.NewFetcher().Prepare(t.Context(), rev, meta); !errors.Is(err, full) || body != nil {
		t.Errorf("Prepare = (body %v, %v), want no body and %v", body != nil, err, full)
	}
}

func TestPrepare_TellsACorruptFileFromACorruptNote(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(2), 1, "Photo.png", []byte("png"))
	w.Opener.Err = errors.New("the blob does not open")

	_, err := w.NewFetcher().Prepare(t.Context(), rev, meta)
	if !errors.Is(err, note.ErrCorruptBlob) || errors.Is(err, transfer.ErrIntegrity) {
		t.Errorf("Prepare(note) = %v, want a corrupt blob without the integrity error", err)
	}

	meta.Kind = note.KindBinary
	_, err = w.NewFetcher().Prepare(t.Context(), rev, meta)
	if !errors.Is(err, note.ErrCorruptBlob) || !errors.Is(err, transfer.ErrIntegrity) {
		t.Errorf("Prepare(file) = %v, want a corrupt blob and the integrity error", err)
	}
}

func TestPrepare_DoesNotPlaceAFileItCannotStage(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(2), 1, "Photo.png", []byte("png"))
	meta.Kind = note.KindBinary
	full := errors.New("the disk is full")
	fetcher := fetch.New(fetch.Deps{Blobs: w.Blobs, Opener: w.Opener, Downloads: failingStage{Downloads: w.Downloads, err: full}, Files: w.Local, Addresses: nil}, pulltest.Vault, w.Remote)

	body, err := fetcher.Prepare(t.Context(), rev, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := body(t.Context(), meta.Path, nil); !errors.Is(err, full) {
		t.Errorf("writing the body = %v, want %v", err, full)
	}
	if len(w.Transfers.Placed) != 0 {
		t.Errorf("placed = %v, want none", w.Transfers.Placed)
	}
}
