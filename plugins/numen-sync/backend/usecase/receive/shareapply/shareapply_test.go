package shareapply_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/receive/shareapply"
)

type stubVerifier struct{ metas map[string]note.Meta }

func (*stubVerifier) Verify(*note.SharedRevision) error { return nil }

func (v *stubVerifier) OpenMeta(rev *note.Revision) (note.Meta, bool) {
	meta, isOpened := v.metas[string(rev.FileID)]
	return meta, isOpened
}

type stubBlobs struct {
	ports.ShareReader
	byID map[string][]byte
	err  error
}

func (b *stubBlobs) GetShareBlob(_ context.Context, _, blobID []byte, _ int64) ([]byte, error) {
	if b.err != nil {
		return nil, b.err
	}
	return b.byID[string(blobID)], nil
}

type applyFixture struct {
	verifier *stubVerifier
	blobs    *stubBlobs
	files    *receivetest.Files
	notes    *receivetest.Notes
	records  *transfer.Table
	progress *restore.Progress
	applier  *shareapply.Applier
}

func newApplyFixture(records ...transfer.FileRecord) *applyFixture {
	files := &receivetest.Files{Data: map[string][]byte{}, Stats: map[string]domain.FileStat{}, ReadErr: map[string]error{}}
	f := &applyFixture{
		verifier: &stubVerifier{metas: map[string]note.Meta{}}, blobs: &stubBlobs{byID: map[string][]byte{}},
		files: files, notes: &receivetest.Notes{Files: files}, records: transfer.NewTable(records), progress: restore.NewProgress(),
	}
	f.applier = shareapply.NewApplier(shareapply.Deps{
		Files: files, Notes: &receivetest.NoteHost{Notes: f.notes}, Blobs: f.blobs, Opener: &receivetest.BlobOpener{}, Records: &receivetest.Records{},
	}, shareapply.Target{VaultID: "Recipes", ShareRootID: []byte("share"), Received: &vaultlink.ShareRecord{}}, f.verifier, f.records, f.progress)
	return f
}

func createID(file byte) []byte { return bytes.Repeat([]byte{file}, 16) }

func createRecord(file byte, path, content string) transfer.FileRecord {
	return transfer.FileRecord{FileID: createID(file), Path: path, BaseHash: note.Hash([]byte(content))}
}

func (f *applyFixture) addNote(file, version byte, path, content string) *note.SharedRevision {
	sum := sha256.Sum256([]byte(content))
	f.verifier.metas[string(createID(file))] = note.Meta{Path: path, Hash: note.Hash([]byte(content)), Size: int64(len(content)), MTime: 10, Key: make([]byte, 32)}
	f.blobs.byID[content] = []byte(content)
	return &note.SharedRevision{Stored: &note.StoredRevision{
		Revision: &note.Revision{FileID: createID(file), FileVersion: uint64(version), BlobID: []byte(content), BlobHash: sum[:]},
		ID:       append(createID(file), version), Seq: 10,
	}}
}

func createRemoval(file, version byte) *note.SharedRevision {
	return &note.SharedRevision{Stored: &note.StoredRevision{
		Revision: &note.Revision{FileID: createID(file), FileVersion: uint64(version), IsDeleted: true}, ID: append(createID(file), version), Seq: 10,
	}}
}

func (f *applyFixture) getPosition() uint64 {
	f.progress.Advance(20)
	return f.progress.GetPosition()
}

func TestApply_RecordsANoteItMovedOrUpdatedWithoutAConflict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, path string
		files      map[string][]byte
		removed    []string
	}{
		{"the same path", "Soup.md", map[string][]byte{"Soup.md": []byte("water")}, nil},
		{"a new path", "Soups/Soup.md", map[string][]byte{"Soup.md": []byte("water")}, []string{"Soup.md"}},
		{"a new path of a note removed here", "Soups/Soup.md", map[string][]byte{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newApplyFixture(createRecord(1, "Soup.md", "water"))
			f.files.Data = tc.files

			if err := f.applier.Apply(t.Context(), f.addNote(1, 2, tc.path, "water, salt")); err != nil {
				t.Fatal(err)
			}

			record, _ := f.records.Get(createID(1))
			if record.Size != int64(len("water, salt")) || record.ModifiedAt != 10 {
				t.Errorf("size = %d and modification time = %d, want the values of the revision", record.Size, record.ModifiedAt)
			}
			if record.Path != tc.path || record.BaseHash != note.Hash([]byte("water, salt")) || !bytes.Equal(record.HeadRev, append(createID(1), 2)) {
				t.Errorf("record = %+v, want the new revision at %s", record, tc.path)
			}
			result := f.progress.GetResult()
			if string(f.files.Data[tc.path]) != "water, salt" || !slices.Equal(result.Applied, []string{tc.path}) || len(result.Conflicts) != 0 {
				t.Errorf("files = %q with the result %+v, want %s applied", f.files.Data, result, tc.path)
			}
			if !slices.Equal(f.notes.Removed, tc.removed) || f.getPosition() != 20 {
				t.Errorf("removed %v and stopped at %d, want %v and 20", f.notes.Removed, f.getPosition(), tc.removed)
			}
		})
	}
}

func TestApply_RefusesARevisionOlderThanTheLastOne(t *testing.T) {
	t.Parallel()
	f := newApplyFixture()
	if err := f.applier.Apply(t.Context(), f.addNote(1, 2, "Soup.md", "water, salt")); err != nil {
		t.Fatal(err)
	}

	err := f.applier.Apply(t.Context(), f.addNote(1, 1, "Soup.md", "water"))

	if !errors.Is(err, share.ErrRolledBack) || string(f.files.Data["Soup.md"]) != "water, salt" {
		t.Errorf("Apply = %v with the text %q, want ErrRolledBack and the newer text", err, f.files.Data["Soup.md"])
	}
}

func TestApply_WaitsForABlobTheServerDoesNotSend(t *testing.T) {
	t.Parallel()
	for _, failure := range []error{note.ErrNoBlob, share.ErrRateLimited} {
		t.Run(failure.Error(), func(t *testing.T) {
			t.Parallel()
			f := newApplyFixture()
			change := f.addNote(1, 1, "Soup.md", "water")
			f.blobs.err = failure

			err := f.applier.Apply(t.Context(), change)

			if !errors.Is(err, failure) || f.getPosition() != 9 {
				t.Errorf("Apply = %v and the next pull starts at %d, want %v and 9", err, f.getPosition(), failure)
			}
			if _, isKnown := f.records.Get(createID(1)); isKnown || len(f.files.Data) != 0 {
				t.Errorf("files = %q and a record is %t, want none", f.files.Data, isKnown)
			}
		})
	}
}

func TestApply_ReportsANoteWhosePathIsAFolder(t *testing.T) {
	t.Parallel()
	f := newApplyFixture()
	f.files.ReadErr["Soup.md"] = host.ErrNotANote

	if err := f.applier.Apply(t.Context(), f.addNote(1, 1, "Soup.md", "water")); err != nil {
		t.Fatal(err)
	}

	if result := f.progress.GetResult(); !slices.Equal(result.Unsaved, []string{"Soup.md"}) || f.getPosition() != 9 {
		t.Errorf("result = %+v and the next pull starts at %d, want Soup.md not saved and 9", result, f.getPosition())
	}
}

func TestApply_RemovesNoFolderAtTheOldPathOfANote(t *testing.T) {
	t.Parallel()
	for name, apply := range map[string]func(f *applyFixture) error{
		"a note that moved": func(f *applyFixture) error {
			return f.applier.Apply(t.Context(), f.addNote(1, 2, "Soups/Soup.md", "water"))
		},
		"a removed note": func(f *applyFixture) error { return f.applier.Apply(t.Context(), createRemoval(1, 2)) },
		"a note the listing of the share does not name": func(f *applyFixture) error {
			return f.applier.RemoveAbsent(t.Context(), map[string]bool{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newApplyFixture(createRecord(1, "Soup.md", "water"))
			f.files.ReadErr["Soup.md"] = host.ErrNotANote

			if err := apply(f); err != nil {
				t.Fatal(err)
			}

			if record, isKnown := f.records.Get(createID(1)); isKnown && record.Path == "Soup.md" {
				t.Error("the record still names the path of the folder")
			}
			if result := f.progress.GetResult(); len(f.notes.Removed) != 0 || len(result.Conflicts) != 0 {
				t.Errorf("removed %v with the result %+v, want nothing removed and no conflict", f.notes.Removed, result)
			}
		})
	}
}

func TestRemoveAbsent_RemovesNoFileAtThePathOfAListedNote(t *testing.T) {
	t.Parallel()
	f := newApplyFixture(createRecord(1, "Bread.md", "flour"), createRecord(2, "Soup.md", "water"), createRecord(3, "Soup.md", "water"))
	f.files.Data["Bread.md"], f.files.Data["Soup.md"] = []byte("flour"), []byte("water")

	if err := f.applier.RemoveAbsent(t.Context(), map[string]bool{string(createID(1)): true, string(createID(3)): true}); err != nil {
		t.Fatal(err)
	}

	if len(f.notes.Removed) != 0 {
		t.Errorf("removed %v, want nothing", f.notes.Removed)
	}
	if records := f.records.List(); len(records) != 2 || !bytes.Equal(records[0].FileID, createID(1)) || !bytes.Equal(records[1].FileID, createID(3)) {
		t.Errorf("records = %+v, want the ones of the two listed notes", records)
	}
}

func TestRemoveAbsent_ReturnsTheErrorOfTheTrashAndDropsNoRecord(t *testing.T) {
	t.Parallel()
	f := newApplyFixture(createRecord(1, "Soup.md", "water"))
	f.files.Data["Soup.md"] = []byte("water")
	f.notes.Err = errors.New("the trash is full")

	err := f.applier.RemoveAbsent(t.Context(), map[string]bool{})

	if _, isKnown := f.records.Get(createID(1)); !errors.Is(err, f.notes.Err) || !isKnown {
		t.Errorf("RemoveAbsent = %v and a record is %t, want %v and the record for the next reset", err, isKnown, f.notes.Err)
	}
}
