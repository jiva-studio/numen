package sharepull

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/receive/shareapply"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/receive/shareverify"
)

func TestPullShare_PlaceAdoptDownloadConflictAndRetire(t *testing.T) {
	t.Parallel()

	t.Run("download creates absent file and updates existing matching base", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		f2 := bytes.Repeat([]byte{2}, 16)
		oldContent := []byte("v1")
		h.files.Data["Existing.md"] = oldContent
		wantStat := domain.FileStat{Size: 2, ModTime: time.Date(2026, time.November, 20, 0, 0, 0, 0, time.UTC)}
		h.files.Stats["Existing.md"] = wantStat
		h.records.Records = []transfer.FileRecord{newPulledRecord(f2, "Existing.md", note.Hash(oldContent), bytes.Repeat([]byte{0x10}, 32))}

		c1 := h.makeShareChange(t, 1, f1, bytes.Repeat([]byte{0xc1}, 16), "New.md", []byte("hello"), 1, 0, h.epochKey0)
		c2 := h.makeShareChange(t, 2, f2, bytes.Repeat([]byte{0xc2}, 16), "Existing.md", []byte("v2"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c1, c2}, NextSeq: 2}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Applied, []string{"New.md", "Existing.md"}) {
			t.Fatalf("Applied = %v, want [New.md Existing.md]", res.Applied)
		}
		if !slices.Equal(h.files.CreateCalls, []string{"New.md"}) || !slices.Equal(h.files.WriteCalls, []string{"Existing.md"}) {
			t.Fatalf("create=%v write=%v", h.files.CreateCalls, h.files.WriteCalls)
		}
		if h.files.LastBaseline != wantStat {
			t.Fatalf("baseline = %+v, want %+v", h.files.LastBaseline, wantStat)
		}
		if string(h.files.Data["New.md"]) != "hello" || string(h.files.Data["Existing.md"]) != "v2" {
			t.Fatalf("files = %q / %q", h.files.Data["New.md"], h.files.Data["Existing.md"])
		}
	})

	t.Run("adopt records head without downloading and retires clean previous path", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		oldBody := []byte("old-body")
		newBody := []byte("same-body")
		h.files.Data["OldName.md"] = oldBody
		h.files.Data["NewName.md"] = newBody
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "OldName.md", note.Hash(oldBody), bytes.Repeat([]byte{0x01}, 32))}

		c := h.makeShareChange(t, 3, f1, bytes.Repeat([]byte{0xc3}, 16), "NewName.md", newBody, 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 3}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if h.shares.blobCalls != 0 {
			t.Fatalf("blobCalls = %d, want 0 for Adopt", h.shares.blobCalls)
		}
		if len(res.Applied) != 0 || len(res.Conflicts) != 0 {
			t.Fatalf("res = %+v, want empty applied and conflicts", res)
		}
		if !slices.Equal(h.notes.Removed, []string{"OldName.md"}) {
			t.Fatalf("removed = %v, want [OldName.md]", h.notes.Removed)
		}
		if len(h.records.Records) != 1 || h.records.Records[0].Path != "NewName.md" {
			t.Fatalf("records = %+v, want path NewName.md", h.records.Records)
		}
	})

	t.Run("retire conflicts when previous path was edited locally", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.files.Data["OldName.md"] = []byte("locally-edited")
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "OldName.md", note.Hash([]byte("original")), bytes.Repeat([]byte{0x01}, 32))}

		c := h.makeShareChange(t, 8, f1, bytes.Repeat([]byte{0xc4}, 16), "NewName.md", []byte("remote-new"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 12}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Conflicts, []string{"OldName.md"}) {
			t.Fatalf("Conflicts = %v, want [OldName.md]", res.Conflicts)
		}
		if len(h.notes.Removed) != 0 {
			t.Fatalf("removed = %v, want empty", h.notes.Removed)
		}
		if h.links.link.ServerSeq != 7 {
			t.Fatalf("ServerSeq = %d, want 7 (held at 8-1)", h.links.link.ServerSeq)
		}
	})

	t.Run("retire succeeds when previous path is already absent and propagates read error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Gone.md", note.Hash([]byte("orig")), bytes.Repeat([]byte{0x01}, 32))}

		c := h.makeShareChange(t, 4, f1, bytes.Repeat([]byte{0xc5}, 16), "Moved.md", []byte("moved"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 4}}

		if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(h.notes.Removed) != 0 {
			t.Fatalf("removed = %v, want empty", h.notes.Removed)
		}

		h2 := newPullHarness(t)
		h2.records.Records = []transfer.FileRecord{newPulledRecord(f1, "ErrPrev.md", note.Hash([]byte("orig")), bytes.Repeat([]byte{0x01}, 32))}
		h2.files.ReadErr["ErrPrev.md"] = errFakePullBoom
		c2 := h2.makeShareChange(t, 4, f1, bytes.Repeat([]byte{0xc6}, 16), "Moved.md", []byte("moved"), 2, 0, h2.epochKey0)
		h2.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c2}, NextSeq: 4}}
		if _, err := h2.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("conflict deduplicates path and holds minimum seq", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		f2 := bytes.Repeat([]byte{2}, 16)
		h.files.Data["Clash.md"] = []byte("local-edit")
		h.files.Data["Other.md"] = []byte("other-local-edit")

		c1 := h.makeShareChange(t, 10, f1, bytes.Repeat([]byte{0xd1}, 16), "Clash.md", []byte("remote1"), 1, 0, h.epochKey0)
		c2 := h.makeShareChange(t, 6, f2, bytes.Repeat([]byte{0xd2}, 16), "Other.md", []byte("remote2"), 1, 0, h.epochKey0)
		c3 := h.makeShareChange(t, 12, f1, bytes.Repeat([]byte{0xd3}, 16), "Clash.md", []byte("remote3"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c1, c2, c3}, NextSeq: 20}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Conflicts, []string{"Clash.md", "Other.md"}) {
			t.Fatalf("Conflicts = %v, want [Clash.md Other.md]", res.Conflicts)
		}
		if h.links.link.ServerSeq != 5 {
			t.Fatalf("ServerSeq = %d, want 5 (min held seq 6-1)", h.links.link.ServerSeq)
		}
	})

	t.Run("stale write and already exists create become conflicts", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		f2 := bytes.Repeat([]byte{2}, 16)
		h.files.Data["Stale.md"] = []byte("base")
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Stale.md", note.Hash([]byte("base")), bytes.Repeat([]byte{1}, 32))}
		h.files.WriteErr["Stale.md"] = host.ErrStale
		h.files.CreateErr["Race.md"] = host.ErrAlreadyExists

		c1 := h.makeShareChange(t, 4, f1, bytes.Repeat([]byte{0xe1}, 16), "Stale.md", []byte("new1"), 2, 0, h.epochKey0)
		c2 := h.makeShareChange(t, 5, f2, bytes.Repeat([]byte{0xe2}, 16), "Race.md", []byte("new2"), 1, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c1, c2}, NextSeq: 10}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Conflicts, []string{"Stale.md", "Race.md"}) {
			t.Fatalf("Conflicts = %v, want [Stale.md Race.md]", res.Conflicts)
		}
		if h.links.link.ServerSeq != 3 {
			t.Fatalf("ServerSeq = %d, want 3", h.links.link.ServerSeq)
		}
	})

	t.Run("download error paths propagate", func(t *testing.T) {
		t.Parallel()

		// Read local error.
		h1 := newPullHarness(t)
		h1.files.ReadErr["A.md"] = errFakePullBoom
		c1 := h1.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h1.epochKey0)
		h1.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c1}, NextSeq: 1}}
		if _, err := h1.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("readLocal err = %v, want %v", err, errFakePullBoom)
		}

		// GetShareBlob error.
		h2 := newPullHarness(t)
		c2 := h2.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h2.epochKey0)
		h2.shares.blobErr = errFakePullBoom
		h2.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c2}, NextSeq: 1}}
		if _, err := h2.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("blobErr = %v, want %v", err, errFakePullBoom)
		}

		// Corrupt blob from opener.
		h3 := newPullHarness(t)
		c3 := h3.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h3.epochKey0)
		h3.opener.Err = errFakePullBoom
		h3.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c3}, NextSeq: 1}}
		if _, err := h3.uc.Execute(t.Context(), testPullVault); !errors.Is(err, note.ErrCorruptBlob) {
			t.Fatalf("opener err = %v, want %v", err, note.ErrCorruptBlob)
		}

		// Create error (non-ErrAlreadyExists).
		h4 := newPullHarness(t)
		c4 := h4.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h4.epochKey0)
		h4.files.CreateErr["A.md"] = errFakePullBoom
		h4.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c4}, NextSeq: 1}}
		if _, err := h4.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("create err = %v, want %v", err, errFakePullBoom)
		}

		// WriteRecords error during download.
		h5 := newPullHarness(t)
		c5 := h5.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h5.epochKey0)
		h5.records.WriteErr = errFakePullBoom
		h5.records.WriteErrAt = 1
		h5.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c5}, NextSeq: 1}}
		if _, err := h5.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("writeRecords err = %v, want %v", err, errFakePullBoom)
		}
	})
}

func TestPullShare_RemoveAndMoveToTrash(t *testing.T) {
	t.Parallel()

	t.Run("unknown file id is a no-op", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		c := h.makeRemovalChange(1, bytes.Repeat([]byte{9}, 16), 1, false)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 1}}

		if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(h.notes.Removed) != 0 {
			t.Fatalf("removed = %v, want empty", h.notes.Removed)
		}
	})

	t.Run("known file matching base is trashed and record deleted for IsDeleted and HasLeft", func(t *testing.T) {
		t.Parallel()
		for _, hasLeft := range []bool{false, true} {
			h := newPullHarness(t)
			f1 := bytes.Repeat([]byte{1}, 16)
			body := []byte("clean")
			h.files.Data["Bye.md"] = body
			h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}

			c := h.makeRemovalChange(2, f1, 2, hasLeft)
			h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 2}}

			if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
				t.Fatalf("hasLeft=%v: unexpected error: %v", hasLeft, err)
			}
			if !slices.Equal(h.notes.Removed, []string{"Bye.md"}) {
				t.Fatalf("hasLeft=%v: removed = %v, want [Bye.md]", hasLeft, h.notes.Removed)
			}
			if len(h.records.Records) != 0 {
				t.Fatalf("hasLeft=%v: records = %+v, want empty", hasLeft, h.records.Records)
			}
		}
	})

	t.Run("already absent local file drops record without calling RemoveNotes", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Missing.md", note.Hash([]byte("old")), bytes.Repeat([]byte{1}, 32))}
		c := h.makeRemovalChange(2, f1, 2, false)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 2}}

		if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(h.notes.Removed) != 0 || len(h.records.Records) != 0 {
			t.Fatalf("removed=%v records=%+v", h.notes.Removed, h.records.Records)
		}
	})

	t.Run("locally modified file conflicts and keeps record for IsDeleted and HasLeft", func(t *testing.T) {
		t.Parallel()
		for _, hasLeft := range []bool{false, true} {
			h := newPullHarness(t)
			f1 := bytes.Repeat([]byte{1}, 16)
			h.files.Data["Edited.md"] = []byte("edited")
			h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Edited.md", note.Hash([]byte("base")), bytes.Repeat([]byte{1}, 32))}
			c := h.makeRemovalChange(5, f1, 2, hasLeft)
			h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 9}}

			res, err := h.uc.Execute(t.Context(), testPullVault)
			if err != nil {
				t.Fatalf("hasLeft=%v: unexpected error: %v", hasLeft, err)
			}
			if !slices.Equal(res.Conflicts, []string{"Edited.md"}) {
				t.Fatalf("hasLeft=%v: Conflicts = %v, want [Edited.md]", hasLeft, res.Conflicts)
			}
			if len(h.notes.Removed) != 0 || len(h.records.Records) != 1 {
				t.Fatalf("hasLeft=%v: removed=%v records=%d", hasLeft, h.notes.Removed, len(h.records.Records))
			}
			if h.links.link.ServerSeq != 4 {
				t.Fatalf("hasLeft=%v: ServerSeq = %d, want 4", hasLeft, h.links.link.ServerSeq)
			}
		}
	})

	t.Run("remove propagates readLocal, RemoveNotes, and per-item errors while ignoring ErrNotExist", func(t *testing.T) {
		t.Parallel()
		f1 := bytes.Repeat([]byte{1}, 16)
		body := []byte("clean")

		// readLocal error.
		h1 := newPullHarness(t)
		h1.files.ReadErr["Bye.md"] = errFakePullBoom
		h1.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h1.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h1.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h1.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("readLocal err = %v, want %v", err, errFakePullBoom)
		}

		// RemoveNotes top-level error.
		h2 := newPullHarness(t)
		h2.files.Data["Bye.md"] = body
		h2.notes.Err = errFakeTrash
		h2.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h2.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h2.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h2.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakeTrash) {
			t.Fatalf("RemoveNotes err = %v, want %v", err, errFakeTrash)
		}

		// Per-item removal error (non-ErrNotExist).
		h3 := newPullHarness(t)
		h3.files.Data["Bye.md"] = body
		h3.notes.Removals = []host.NoteRemoval{{Path: "Bye.md", Err: errFakeTrash}}
		h3.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h3.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h3.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h3.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakeTrash) {
			t.Fatalf("item err = %v, want %v", err, errFakeTrash)
		}

		// Per-item ErrNotExist is ignored and record is removed.
		h4 := newPullHarness(t)
		h4.files.Data["Bye.md"] = body
		h4.notes.Removals = []host.NoteRemoval{{Path: "Bye.md", Err: host.ErrNotExist}}
		h4.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h4.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h4.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h4.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("ErrNotExist item: err = %v, want nil", err)
		}
		if len(h4.records.Records) != 0 {
			t.Fatalf("records = %+v, want empty", h4.records.Records)
		}
	})
}

func newPulledRecord(fileID []byte, path, baseHash string, headRev []byte) transfer.FileRecord {
	record := transfer.NewEmptyRecord()
	record.FileID, record.Path, record.BaseHash, record.HeadRev = fileID, path, baseHash, headRev
	return record
}

// shareRuns builds the applier of each pull of a received share over the fakes, the way the backend builds it.
type shareRuns struct {
	host    ports.Host
	notes   ports.NoteHost
	shares  ports.ShareReader
	opener  ports.BlobOpener
	records ports.Records
	format  note.ShareRevisionFormat
}

func (r shareRuns) Build(state RunState) Applier {
	verifier := shareverify.NewVerifier(r.format, syncformat.New(), shareverify.Share{
		RootID: state.ShareRootID, VaultID: state.Received.VaultID, Epoch: state.Received.Epoch, Authors: state.Authors, Keys: state.Keys,
	})
	return shareapply.NewApplier(
		shareapply.Deps{Files: r.host.GetFiles(state.VaultID), Notes: r.notes, Blobs: r.shares, Opener: r.opener, Records: r.records},
		shareapply.Target{VaultID: state.VaultID, ShareRootID: state.ShareRootID, Received: state.Received}, verifier, state.Records, state.Progress,
	)
}
