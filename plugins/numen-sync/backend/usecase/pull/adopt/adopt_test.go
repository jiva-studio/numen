package adopt_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
)

func TestSetRecord_RemovesTheUnchangedFileAtThePreviousPath(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	prev := transfer.FileRecord{FileID: fileID, Path: "old.md", BaseHash: "h1", BlobID: []byte{1}}
	next := transfer.FileRecord{FileID: fileID, Path: "new.md", BaseHash: "h2", BlobID: []byte{2}}
	w.SetRecords(prev)
	w.Files.Stats["old.md"] = domain.FileStat{Path: "old.md", Hash: "h1"}

	if err := w.NewAdopter().SetRecord(t.Context(), next, prev, true); err != nil {
		t.Fatalf("SetRecord() err = %v", err)
	}
	if len(w.Transfers.Removals) != 1 || w.Transfers.Removals[0].Path != "old.md" {
		t.Errorf("removed = %+v, want [old.md]", w.Transfers.Removals)
	}
}

func TestSetRecord_KeepsAPreviousFileChangedHere(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	prev := transfer.FileRecord{FileID: fileID, Path: "old.md", BaseHash: "h1", BlobID: []byte{1}}
	next := transfer.FileRecord{FileID: fileID, Path: "new.md", BaseHash: "h2", BlobID: []byte{2}}
	w.Files.Stats["old.md"] = domain.FileStat{Path: "old.md", Hash: "modified"}

	if err := w.NewAdopter().SetRecord(t.Context(), next, prev, true); err != nil {
		t.Fatalf("SetRecord() err = %v", err)
	}
	if len(w.Transfers.Removals) != 0 {
		t.Errorf("removed = %+v, want none", w.Transfers.Removals)
	}
}

func TestSetRecord_MovesACaseAliasToTheNewName(t *testing.T) {
	cases := []struct {
		name    string
		moveErr error
		want    string
		isErr   bool
	}{
		{name: "moved", moveErr: nil, want: "dir/note.md", isErr: false},
		{name: "stale", moveErr: host.ErrStale, want: "dir/Note.md", isErr: false},
		{name: "not a note", moveErr: host.ErrNotANote, want: "dir/note.md", isErr: false},
		{name: "already exists", moveErr: host.ErrAlreadyExists, want: "dir/note.md", isErr: false},
		{name: "failed", moveErr: errors.New("move boom"), want: "", isErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := pulltest.NewWorld(t)
			fileID := pulltest.MakeFileID(1)
			prev := transfer.FileRecord{FileID: fileID, Path: "dir/Note.md", BaseHash: "h1", BlobID: []byte{1}}
			next := transfer.FileRecord{FileID: fileID, Path: "dir/note.md", BaseHash: "h2", BlobID: []byte{2}}
			w.Files.Stats["dir/Note.md"] = domain.FileStat{Path: "dir/Note.md", Hash: "h1"}
			w.Files.Stats["dir/note.md"] = domain.FileStat{Path: "dir/note.md", Hash: "h1"}
			w.Transfers.MoveErr = tc.moveErr

			err := w.NewAdopter().SetRecord(t.Context(), next, prev, true)
			if tc.isErr {
				if err == nil {
					t.Fatal("SetRecord() = nil, want the move error")
				}
				return
			}
			if err != nil {
				t.Fatalf("SetRecord() err = %v", err)
			}
			if got, _ := w.Records.Get(fileID); got.Path != tc.want {
				t.Errorf("record path = %q, want %q", got.Path, tc.want)
			}
			moves := w.Transfers.Moves
			if len(moves) != 1 || moves[0].Baseline == nil || moves[0].Baseline.Path != "dir/note.md" {
				t.Errorf("moves = %+v, want one over the file read at the new name", moves)
			}
		})
	}
}

func TestSetRecord_KeepsAPreviousPathAnotherRecordClaims(t *testing.T) {
	w := pulltest.NewWorld(t)
	id1, id2 := pulltest.MakeFileID(1), pulltest.MakeFileID(2)
	prev := transfer.FileRecord{FileID: id1, Path: "Note.md", BaseHash: "h1", BlobID: []byte{1}}
	other := transfer.FileRecord{FileID: id2, Path: "NOTE.md", BaseHash: "h1"}
	w.SetRecords(prev, other)
	stat := domain.FileStat{Path: "Note.md", Size: 10, ModTime: w.Clock.Time, Hash: "h1"}
	w.Files.Stats["Note.md"] = stat
	w.Files.Stats["NOTE.md"] = stat
	next := transfer.FileRecord{FileID: id1, Path: "other.md", BaseHash: "h2", BlobID: []byte{2}}

	if err := w.NewAdopter().SetRecord(t.Context(), next, prev, true); err != nil {
		t.Fatalf("SetRecord() err = %v", err)
	}
	if got, _ := w.Records.Get(id1); got.Path != "other.md" || len(w.Transfers.Removals) != 0 || len(w.Transfers.Moves) != 0 {
		t.Errorf("record path = %q, removed = %+v, moved = %+v", got.Path, w.Transfers.Removals, w.Transfers.Moves)
	}
}

func TestSetRecord_IgnoresAPreviousFileTheHostCannotRemove(t *testing.T) {
	for _, ignored := range []error{host.ErrNotExist, host.ErrNotANote, host.ErrStale} {
		w := pulltest.NewWorld(t)
		fileID := pulltest.MakeFileID(1)
		prev := transfer.FileRecord{FileID: fileID, Path: "a.md", BaseHash: "h1", BlobID: []byte{1}}
		next := transfer.FileRecord{FileID: fileID, Path: "b.md", BaseHash: "h2", BlobID: []byte{2}}
		w.Files.Stats["a.md"] = domain.FileStat{Path: "a.md", Hash: "h1"}
		w.Transfers.RemoveErr = ignored
		if err := w.NewAdopter().SetRecord(t.Context(), next, prev, true); err != nil {
			t.Errorf("SetRecord(%v) = %v, want nil", ignored, err)
		}
	}
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	prev := transfer.FileRecord{FileID: fileID, Path: "a.md", BaseHash: "h1", BlobID: []byte{1}}
	next := transfer.FileRecord{FileID: fileID, Path: "b.md", BaseHash: "h2", BlobID: []byte{2}}
	w.Files.Stats["a.md"] = domain.FileStat{Path: "a.md", Hash: "h1"}
	wantErr := errors.New("io fail")
	w.Transfers.RemoveErr = wantErr
	if err := w.NewAdopter().SetRecord(t.Context(), next, prev, true); !errors.Is(err, wantErr) {
		t.Errorf("SetRecord(io fail) = %v, want %v", err, wantErr)
	}
}

func TestMakeRecord_ReusesTheSealedKeyOfTheSameBlob(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	rev, meta := w.MakeRevision(t, 1, fileID, 2, "a.md", []byte("x"))
	prev := transfer.FileRecord{FileID: fileID, BlobID: rev.Revision.BlobID, SealedKey: []byte("reused")}

	rec, err := w.NewAdopter().MakeRecord(t.Context(), rev, meta, prev, true)
	if err != nil || string(rec.SealedKey) != "reused" || w.Crypto.SealCalls != 0 {
		t.Fatalf("MakeRecord(reuse) = (%q, %v, calls=%d)", rec.SealedKey, err, w.Crypto.SealCalls)
	}

	prev.BlobID = []byte{0xff}
	rec, err = w.NewAdopter().MakeRecord(t.Context(), rev, meta, prev, true)
	if err != nil || !bytes.HasPrefix(rec.SealedKey, []byte("sealed:")) || w.Crypto.SealCalls != 1 {
		t.Fatalf("MakeRecord(new blob) = (%q, %v, calls=%d)", rec.SealedKey, err, w.Crypto.SealCalls)
	}

	w.Crypto.SealErr = errors.New("seal failed")
	if _, err := w.NewAdopter().MakeRecord(t.Context(), rev, meta, transfer.FileRecord{}, false); err == nil {
		t.Fatalf("MakeRecord(seal err) = nil, want error")
	}
}

func TestAdopt_SetsTheRecordWithoutWriting(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	rev, meta := w.MakeRevision(t, 1, fileID, 1, "same.md", []byte("same"))

	if err := w.NewAdopter().Adopt(t.Context(), rev, meta, transfer.FileRecord{}, false); err != nil {
		t.Fatal(err)
	}
	if rec, ok := w.Records.Get(fileID); !ok || rec.BaseHash != meta.Hash || !slices.Equal(rec.HeadRev, rev.ID) {
		t.Errorf("record = (%+v, %v)", rec, ok)
	}
	if len(w.Files.Created) != 0 || len(w.Files.Written) != 0 {
		t.Errorf("adopt wrote files")
	}
}
