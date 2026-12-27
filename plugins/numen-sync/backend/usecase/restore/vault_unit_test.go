package restore

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/restore/serverheads"
)

func TestRecoverVault_ValidatesLinkKeysAndRecords(t *testing.T) {
	t.Parallel()

	t.Run("read link error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("read link failed")
		f.state.readLinkErr = wantErr

		err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("invalid remote vault hex", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.state.link.RemoteVaultID = "not-hex!"

		err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
		if err == nil {
			t.Fatal("err = nil, want hex decode error")
		}
	})

	t.Run("open keys error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("cannot decrypt key")
		f.crypto.openErr = wantErr

		err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("read records error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("read records failed")
		f.state.readRecErr = wantErr

		err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}

func TestRecoverVault_MultiEpochKeysPaginationAndEpochChecks(t *testing.T) {
	t.Parallel()

	t.Run("opens later epoch keys across multiple pages and adopts matching note", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		key1 := makeTestKey(0x31)
		key2 := makeTestKey(0x32)
		sealed1, err := f.crypto.SealData(t.Context(), vaultlink.GetEpochKeyContext(f.remoteID, 1), key1[:])
		if err != nil {
			t.Fatal(err)
		}
		sealed2, err := f.crypto.SealData(t.Context(), vaultlink.GetEpochKeyContext(f.remoteID, 2), key2[:])
		if err != nil {
			t.Fatal(err)
		}
		f.state.link.LaterKeys = []vaultlink.SealedKey{
			{Epoch: 1, Sealed: sealed1},
			{Epoch: 2, Sealed: sealed2},
		}

		epochID := makeTestID(0xEE)
		f.epochs.id = epochID

		file1 := makeTestID(0x01)
		file2 := makeTestID(0x02)
		fileBad := makeTestID(0x03)
		stat1 := f.addLocalFile("epoch1.md", []byte("one"), 3)
		stat2 := f.addLocalFile("epoch2.md", []byte("two"), 3)

		rev1 := f.newSignedRevision(t, key1, 1, file1, nil, makeTestID(0xB1), 2, "epoch1.md", stat1.Hash, false)
		rev2 := f.newSignedRevision(t, key2, 2, file2, nil, makeTestID(0xB2), 3, "epoch2.md", stat2.Hash, false)
		revBadGood := f.newSignedRevision(t, f.key0, 0, fileBad, nil, makeTestID(0xB3), 1, "bad.md", "h", false)
		revBadForged := f.newSignedRevision(t, f.key0, 0, fileBad, nil, makeTestID(0xB4), 2, "bad.md", "h", false)
		revBadForged.Revision.Signature = bytes.Repeat([]byte{0x00}, 64)

		f.state.records = []transfer.FileRecord{
			{FileID: file1, Path: "epoch1.md", BaseHash: "old1", HeadRev: makeTestID(0x91), Version: 1, Kind: note.KindMarkdown},
			{FileID: file2, Path: "epoch2.md", BaseHash: "old2", HeadRev: makeTestID(0x92), Version: 1, Kind: note.KindMarkdown},
		}
		f.revisions.pages = []note.RevisionPage{
			{Changes: []*note.StoredRevision{rev1, revBadGood}, NextSeq: 5, HasMore: true, RestoreEpochID: epochID},
			{Changes: []*note.StoredRevision{rev2, revBadForged}, NextSeq: 10, HasMore: false, RestoreEpochID: epochID},
		}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(f.revisions.sinces, []uint64{0, 5}) {
			t.Errorf("page sinces = %v, want [0 5]", f.revisions.sinces)
		}
		if !bytes.Equal(f.state.link.RestoreEpochID, epochID) {
			t.Errorf("RestoreEpochID = %x, want %x", f.state.link.RestoreEpochID, epochID)
		}
		if f.state.link.Recovery != nil || f.state.link.ServerSeq != 0 || f.state.link.HighSeq != 0 {
			t.Errorf("final link state = recovery %v seq %d high %d, want nil 0 0", f.state.link.Recovery, f.state.link.ServerSeq, f.state.link.HighSeq)
		}
		if len(f.commit.inputs) != 0 || len(f.remove.inputs) != 0 {
			t.Errorf("commits = %d, removals = %d, want 0 each for adopted notes", len(f.commit.inputs), len(f.remove.inputs))
		}
		if len(f.state.records) != 2 || !bytes.Equal(f.state.records[0].HeadRev, rev1.ID) || f.state.records[0].Version != 2 || f.state.records[0].Kind != note.KindMarkdown {
			t.Errorf("record[0] = %+v, want adopted rev1 preserving Kind", f.state.records[0])
		}
		if !bytes.Equal(f.state.records[1].HeadRev, rev2.ID) || f.state.records[1].Version != 3 {
			t.Errorf("record[1] = %+v, want adopted rev2", f.state.records[1])
		}
	})

	t.Run("fails when restore epoch changes between pages", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.revisions.pages = []note.RevisionPage{
			{NextSeq: 5, HasMore: true, RestoreEpochID: makeTestID(0xA1)},
			{NextSeq: 10, HasMore: false, RestoreEpochID: makeTestID(0xA2)},
		}

		err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
		if !errors.Is(err, serverheads.ErrEpochMoved) {
			t.Fatalf("err = %v, want ErrEpochMoved", err)
		}
	})

	t.Run("skips epoch lookup when claimed epoch is empty", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.revisions.pages = []note.RevisionPage{{RestoreEpochID: nil}}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if f.epochs.calls != 0 {
			t.Errorf("GetRestoreID calls = %d, want 0", f.epochs.calls)
		}
	})

	t.Run("epoch lookup errors and mismatches", func(t *testing.T) {
		t.Parallel()
		claimed := makeTestID(0xAA)

		cases := []struct {
			name    string
			id      []byte
			err     error
			wantErr error
		}{
			{name: "epochs error", err: errors.New("epoch rpc failed"), wantErr: nil},
			{name: "nil announced epoch", id: nil, wantErr: ErrEpochUntrusted},
			{name: "mismatched epoch", id: makeTestID(0xBB), wantErr: ErrEpochUntrusted},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				f := newRestoreFixture(t)
				f.revisions.pages = []note.RevisionPage{{RestoreEpochID: claimed}}
				f.epochs.id = tc.id
				f.epochs.err = tc.err

				err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
				if tc.err != nil {
					if !errors.Is(err, tc.err) {
						t.Fatalf("err = %v, want %v", err, tc.err)
					}
					return
				}
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				if got := f.state.link.RestoreEpochID; len(got) != 0 {
					t.Errorf("epoch id of the link = %x, want none", got)
				}
			})
		}
	})
}

func TestRecoverVault_SendsANoteAgainWhenTheHeadOfTheServerHasABadSignature(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)
	fileID := makeTestID(0x01)
	stat := f.addLocalFile("Plan.md", []byte("tea"), 3)
	forged := f.newSignedRevision(t, f.key0, 0, fileID, nil, makeTestID(0xB1), 2, "Plan.md", stat.Hash, false)
	forged.Revision.Signature = bytes.Repeat([]byte{0x00}, 64)
	f.state.records = []transfer.FileRecord{{FileID: fileID, Path: "Plan.md", BaseHash: stat.Hash, HeadRev: makeTestID(0x91), Version: 1}}
	f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{forged}}}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	if len(f.commit.inputs) != 1 || len(f.commit.inputs[0].Files) != 1 || f.commit.inputs[0].Files[0].Path != "Plan.md" {
		t.Errorf("commit inputs = %+v, want Plan.md sent again", f.commit.inputs)
	}
	if bytes.Equal(f.state.records[0].HeadRev, forged.ID) {
		t.Error("the record has the head with the bad signature")
	}
}

func TestRecoverVault_PropagatesHeadReadingErrors(t *testing.T) {
	t.Parallel()

	t.Run("identity error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("identity failed")
		f.identity.err = wantErr

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("chain error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("chain failed")
		f.chain.err = wantErr

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("invalid chain", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.chain.raw = []byte("invalid-chain")

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err == nil {
			t.Fatal("err = nil, want chain parse error")
		}
	})

	t.Run("revisions page error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("page failed")
		f.revisions.err = wantErr

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("check page error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.format.checkPageErr = note.ErrPageStuck

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, note.ErrPageStuck) {
			t.Fatalf("err = %v, want ErrPageStuck", err)
		}
	})
}

func (f *restoreFixture) addAbsentFile(path, hash string, isListed bool) {
	f.files.statErr[path] = host.ErrFileAbsent
	f.files.readErr[path] = host.ErrFileAbsent
	if isListed {
		f.absent.files = append(f.absent.files, host.AbsentFile{Path: path, Size: note.SmallFileLimit + 1, ModTime: f.now, Hash: hash})
	}
}

func (f *restoreFixture) findRecord(fileID []byte) (transfer.FileRecord, bool) {
	at := slices.IndexFunc(f.state.records, func(r transfer.FileRecord) bool { return bytes.Equal(r.FileID, fileID) })
	if at < 0 {
		return transfer.FileRecord{}, false
	}
	return f.state.records[at], true
}

func isSameRecord(a, b transfer.FileRecord) bool {
	return bytes.Equal(a.FileID, b.FileID) && a.Path == b.Path && a.BaseHash == b.BaseHash && bytes.Equal(a.HeadRev, b.HeadRev) && a.Version == b.Version
}

func (f *restoreFixture) checkRecoveryFinished(t *testing.T) {
	t.Helper()
	if f.state.link.Recovery != nil || f.state.link.ServerSeq != 0 {
		t.Errorf("link = recovery %+v server seq %d, want the recovery finished", f.state.link.Recovery, f.state.link.ServerSeq)
	}
	if f.absent.changes != 0 {
		t.Errorf("changes of the absent list = %d, want none", f.absent.changes)
	}
}
