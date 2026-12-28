package folder_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
)

func TestApply_MovesAFolderWhoseFilesAllMoveTogether(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev1, meta1 := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 2, "dst/a.md", []byte("one"))
	rev2, meta2 := w.MakeRevision(t, 2, pulltest.MakeFileID(2), 2, "dst/sub/b.md", []byte("two"))
	rec1 := pulltest.MakeRecord(rev1, meta1, "src/a.md", 1)
	rec2 := pulltest.MakeRecord(rev2, meta2, "src/sub/b.md", 1)
	sibling := transfer.FileRecord{FileID: pulltest.MakeFileID(3), Path: "src2/keep.md", BaseHash: "h3", Version: 1}
	w.SetRecords(rec1, rec2, sibling)
	w.Files.Stats["src/a.md"] = domain.FileStat{Path: "src/a.md", Hash: meta1.Hash}
	w.Files.Stats["src/sub/b.md"] = domain.FileStat{Path: "src/sub/b.md", Hash: meta2.Hash}

	if err := w.NewFolders().Apply(t.Context(), []*note.StoredRevision{rev1, rev2}); err != nil {
		t.Fatalf("Apply() err = %v, want nil", err)
	}
	if len(w.Transfers.Moves) != 1 {
		t.Fatalf("moves = %d, want 1", len(w.Transfers.Moves))
	}
	if call := w.Transfers.Moves[0]; call.From != "src" || call.To != "dst" || call.Baseline != nil {
		t.Errorf("move = %+v, want src to dst without a baseline", call)
	}
	if !slices.Equal(w.Progress.GetResult().Applied, []string{"dst/a.md", "dst/sub/b.md"}) {
		t.Errorf("applied = %v, want [dst/a.md dst/sub/b.md]", w.Progress.GetResult().Applied)
	}
	got1, _ := w.Records.Get(rec1.FileID)
	got2, _ := w.Records.Get(rec2.FileID)
	got3, _ := w.Records.Get(sibling.FileID)
	if got1.Path != "dst/a.md" || got2.Path != "dst/sub/b.md" || got3.Path != "src2/keep.md" {
		t.Errorf("records paths = [%s, %s, %s], want [dst/a.md, dst/sub/b.md, src2/keep.md]", got1.Path, got2.Path, got3.Path)
	}
}

func TestApply_SkipsAFolderOfOneFileOrWithAFileThatStays(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev1, meta1 := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 2, "dst/a.md", []byte("one"))
	rev2, meta2 := w.MakeRevision(t, 2, pulltest.MakeFileID(2), 2, "dst/b.md", []byte("two"))
	rec1 := pulltest.MakeRecord(rev1, meta1, "src/a.md", 1)
	rec2 := pulltest.MakeRecord(rev2, meta2, "src/b.md", 1)
	extra := transfer.FileRecord{FileID: pulltest.MakeFileID(3), Path: "src/stay.md", BaseHash: "h3", Version: 1}
	w.Files.Stats["src/a.md"] = domain.FileStat{Path: "src/a.md", Hash: meta1.Hash}
	w.Files.Stats["src/b.md"] = domain.FileStat{Path: "src/b.md", Hash: meta2.Hash}

	w.SetRecords(rec1)
	if err := w.NewFolders().Apply(t.Context(), []*note.StoredRevision{rev1}); err != nil {
		t.Fatalf("single file Apply() err = %v", err)
	}
	w.SetRecords(rec1, rec2, extra)
	if err := w.NewFolders().Apply(t.Context(), []*note.StoredRevision{rev1, rev2}); err != nil {
		t.Fatalf("partial folder Apply() err = %v", err)
	}
	if len(w.Transfers.Moves) != 0 {
		t.Errorf("moves = %+v, want none", w.Transfers.Moves)
	}
}

func TestApply_SkipsRevisionsThatAreNotAMoveOfTheSameContent(t *testing.T) {
	w := pulltest.NewWorld(t)
	revValid, metaValid := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 2, "dst/a.md", []byte("one"))
	revUnknown, _ := w.MakeRevision(t, 2, pulltest.MakeFileID(9), 2, "dst/u.md", []byte("u"))
	revDeleted := w.MakeRemoval(3, pulltest.MakeFileID(2), 2)
	revSamePath, metaSamePath := w.MakeRevision(t, 4, pulltest.MakeFileID(3), 2, "src/same.md", []byte("same"))
	revDiffBlob, metaDiffBlob := w.MakeRevision(t, 5, pulltest.MakeFileID(4), 2, "dst/diff.md", []byte("diff"))
	revRegressed, metaRegressed := w.MakeRevision(t, 6, pulltest.MakeFileID(5), 1, "dst/reg.md", []byte("reg"))

	recDiff := pulltest.MakeRecord(revDiffBlob, metaDiffBlob, "src/diff.md", 1)
	recDiff.BlobID = []byte("other-blob-id-16")
	w.SetRecords(
		pulltest.MakeRecord(revValid, metaValid, "src/a.md", 1),
		transfer.FileRecord{FileID: pulltest.MakeFileID(2), Path: "src/del.md", Version: 1},
		pulltest.MakeRecord(revSamePath, metaSamePath, "src/same.md", 1),
		recDiff,
		pulltest.MakeRecord(revRegressed, metaRegressed, "src/reg.md", 2),
	)
	page := []*note.StoredRevision{nil, revValid, revUnknown, revDeleted, revSamePath, revDiffBlob, revRegressed}
	if err := w.NewFolders().Apply(t.Context(), page); err != nil {
		t.Fatalf("Apply() err = %v, want nil", err)
	}
	if len(w.Transfers.Moves) != 0 {
		t.Errorf("moves = %+v, want none", w.Transfers.Moves)
	}
}

func makeFolderMove(t *testing.T) (*pulltest.World, []*note.StoredRevision) {
	t.Helper()
	w := pulltest.NewWorld(t)
	rev1, meta1 := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 2, "dst/a.md", []byte("one"))
	rev2, meta2 := w.MakeRevision(t, 2, pulltest.MakeFileID(2), 2, "dst/b.md", []byte("two"))
	w.SetRecords(pulltest.MakeRecord(rev1, meta1, "src/a.md", 1), pulltest.MakeRecord(rev2, meta2, "src/b.md", 1))
	w.Files.Stats["src/a.md"] = domain.FileStat{Path: "src/a.md", Hash: meta1.Hash}
	w.Files.Stats["src/b.md"] = domain.FileStat{Path: "src/b.md", Hash: meta2.Hash}
	return w, []*note.StoredRevision{rev1, rev2}
}

func TestApply_SkipsAFolderWithAFileMissingHere(t *testing.T) {
	w, page := makeFolderMove(t)
	delete(w.Files.Stats, "src/b.md")

	if err := w.NewFolders().Apply(t.Context(), page); err != nil {
		t.Fatalf("Apply() err = %v, want nil", err)
	}
	if len(w.Transfers.Moves) != 0 {
		t.Errorf("moves = %+v, want none", w.Transfers.Moves)
	}
}

func TestApply_SkipsAFolderWithAFileThatIsAFolderHere(t *testing.T) {
	w, page := makeFolderMove(t)
	w.Files.StatErr["src/b.md"] = host.ErrIsFolder

	if err := w.NewFolders().Apply(t.Context(), page); err != nil {
		t.Fatalf("Apply() err = %v, want nil", err)
	}
	if len(w.Transfers.Moves) != 0 {
		t.Errorf("moves = %+v, want none", w.Transfers.Moves)
	}
}

func TestApply_ReturnsTheErrorOfReadingAFile(t *testing.T) {
	w, page := makeFolderMove(t)
	statErr := errors.New("stat failed")
	w.Files.StatErr["src/b.md"] = statErr

	if err := w.NewFolders().Apply(t.Context(), page); !errors.Is(err, statErr) {
		t.Fatalf("Apply() = %v, want %v", err, statErr)
	}
}

func TestApply_IgnoresAFolderMoveTheHostAlreadyMade(t *testing.T) {
	for _, benign := range []error{host.ErrAlreadyExists, host.ErrNotExist} {
		w, page := makeFolderMove(t)
		w.Transfers.MoveErr = benign
		if err := w.NewFolders().Apply(t.Context(), page); err != nil {
			t.Fatalf("Apply(%v) = %v, want nil", benign, err)
		}
		if len(w.Progress.GetResult().Applied) != 0 {
			t.Errorf("applied = %v, want none", w.Progress.GetResult().Applied)
		}
	}
	w, page := makeFolderMove(t)
	fatalErr := errors.New("folder rename io error")
	w.Transfers.MoveErr = fatalErr
	if err := w.NewFolders().Apply(t.Context(), page); !errors.Is(err, fatalErr) {
		t.Fatalf("Apply() = %v, want %v", err, fatalErr)
	}
}

func TestApply_CountsAFileOnceInAPage(t *testing.T) {
	w := pulltest.NewWorld(t)
	body := []byte("p")
	first, metaFirst := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 2, "y/p.md", body)
	away, _ := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 3, "z/p.md", body)
	back, _ := w.MakeRevision(t, 3, pulltest.MakeFileID(1), 4, "y/p.md", body)
	for _, stored := range []*note.StoredRevision{away, back} {
		stored.Revision.BlobID = first.Revision.BlobID
		*stored = *w.Store(stored.Seq, stored.Revision)
	}
	keptFile := transfer.FileRecord{FileID: pulltest.MakeFileID(2), Path: "x/q.md", BaseHash: "hq", BlobID: []byte("q-blob-id-16byte"), Version: 1}
	w.SetRecords(pulltest.MakeRecord(first, metaFirst, "x/p.md", 1), keptFile)
	w.Files.Stats["x/p.md"] = domain.FileStat{Path: "x/p.md", Hash: metaFirst.Hash}
	w.Files.Stats["x/q.md"] = domain.FileStat{Path: "x/q.md", Hash: "hq"}

	if err := w.NewFolders().Apply(t.Context(), []*note.StoredRevision{first, away, back}); err != nil {
		t.Fatalf("Apply() err = %v, want nil", err)
	}
	for _, call := range w.Transfers.Moves {
		if call.From == "x" {
			t.Errorf("move %q to %q: the folder x moved with q.md although only p.md moved", call.From, call.To)
		}
	}
	if got, _ := w.Records.Get(keptFile.FileID); got.Path != "x/q.md" {
		t.Errorf("record of q.md = %q, want x/q.md where the server keeps it", got.Path)
	}
}
