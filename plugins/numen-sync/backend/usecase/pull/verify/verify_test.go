package verify_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/verify"
)

func TestCheck_RefusesAnEmptyRevision(t *testing.T) {
	w := pulltest.NewWorld(t)
	if _, err := w.Verifier.Check(nil); !errors.Is(err, note.ErrUnverified) {
		t.Errorf("Check(nil) = %v, want ErrUnverified", err)
	}
	if _, err := w.Verifier.Check(&note.StoredRevision{Seq: 4}); !errors.Is(err, note.ErrUnverified) {
		t.Errorf("Check(nil revision) = %v, want ErrUnverified", err)
	}
}

func TestCheck_NeedsTheKeyOfTheEpochOfALiveRevision(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, _ := w.MakeRevision(t, 7, pulltest.MakeFileID(1), 1, "e.md", []byte("x"))
	rev.Revision.Epoch = 99
	if _, err := w.Verifier.Check(rev); !errors.Is(err, note.ErrUnknownEpoch) {
		t.Fatalf("Check(unknown epoch) = %v, want ErrUnknownEpoch", err)
	}

	del := w.MakeRemoval(8, pulltest.MakeFileID(2), 1)
	del.Revision.Epoch = 99
	del = w.Store(8, del.Revision)
	if _, err := w.Verifier.Check(del); err != nil {
		t.Errorf("Check(deleted unknown epoch) = %v, want nil", err)
	}
}

func TestCheck_RefusesARevisionOfAnAuthorThePersonDoesNotTrust(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Input.IsAuthor = func([]byte) bool { return false }
	w.Build()
	rev, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Plan.md", []byte("tea"))

	if _, err := w.Verifier.Check(rev); !errors.Is(err, note.ErrUnverified) {
		t.Errorf("Check() = %v, want ErrUnverified", err)
	}
}

func TestCheck_RefusesARemovalOfAnotherVault(t *testing.T) {
	w := pulltest.NewWorld(t)
	removal := w.MakeRemoval(4, pulltest.MakeFileID(1), 2)
	removal.Revision.VaultID = pulltest.MakeFileID(7)
	removal = w.Store(4, removal.Revision)

	if _, err := w.Verifier.Check(removal); !errors.Is(err, note.ErrUnverified) {
		t.Errorf("Check() = %v, want ErrUnverified", err)
	}
}

func TestCheck_RefusesAKeyOfTheWrongLength(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "a.md", []byte("x"))
	if _, err := w.Verifier.Check(rev); err != nil {
		t.Fatalf("Check(epoch 0) = %v, want nil", err)
	}
	short := verify.New(w.Format, syncformat.New(), w.Remote, []vaultlink.VaultKey{{Epoch: 0, Key: []byte("short")}}, w.Input)
	if _, err := short.Check(rev); !errors.Is(err, note.ErrUnknownEpoch) {
		t.Errorf("Check(short key) = %v, want ErrUnknownEpoch", err)
	}
}

func TestCheck_OpensASharedRevisionInItsFolder(t *testing.T) {
	w := pulltest.NewWorld(t)
	shareID := pulltest.MakeFileID(0x77)
	shareKey := pulltest.MakeKey(0x88)
	w.Input.Shares = []share.Root{{ID: shareID, Folder: "team", Epoch: 1, Keys: share.Keys{{Epoch: 1, Key: shareKey[:]}}}}
	w.Build()

	makeShared := func(seq uint64, rootID []byte, epoch uint32, relPath string, revKey []byte, isDeleted bool) *note.StoredRevision {
		fileID := pulltest.MakeFileID(byte(seq & 0xff))
		var sealed []byte
		if !isDeleted {
			var err error
			meta := note.Meta{Path: relPath, Size: 3, Hash: note.Hash([]byte("abc")), Key: revKey, Kind: note.KindMarkdown}
			sealed, err = syncformat.New().SealShareMeta(bytes.NewReader(bytes.Repeat([]byte{byte(seq & 0xff)}, 64)), shareKey, shareID, fileID, epoch, meta)
			if err != nil {
				t.Fatalf("share.SealMeta: %v", err)
			}
		}
		return w.Store(seq, &note.Revision{
			VaultID: w.Remote, FileID: fileID, ShareRootID: rootID, Epoch: epoch, EncryptedMeta: sealed, IsDeleted: isDeleted,
			FileVersion: 1, AuthorKey: bytes.Repeat([]byte{0x01}, 32), Signature: bytes.Repeat([]byte{0x02}, 64),
		})
	}

	validKey := pulltest.MakeKey(0x99)
	meta, err := w.Verifier.Check(makeShared(1, shareID, 1, "doc.md", validKey[:], false))
	if err != nil || meta.Path != "team/doc.md" {
		t.Fatalf("Check(good share) = (%q, %v), want (team/doc.md, nil)", meta.Path, err)
	}
	if _, err := w.Verifier.Check(makeShared(2, shareID, 99, "", nil, true)); err != nil {
		t.Errorf("Check(deleted share) = %v, want nil", err)
	}
	if _, err := w.Verifier.Check(makeShared(3, shareID, 1, "../outside.md", validKey[:], false)); !errors.Is(err, note.ErrUnverified) {
		t.Errorf("Check(escaped path) = %v, want ErrUnverified", err)
	}
	if _, err := w.Verifier.Check(makeShared(4, shareID, 1, "short.md", []byte{1, 2, 3}, false)); !errors.Is(err, note.ErrUnverified) {
		t.Errorf("Check(short key) = %v, want ErrUnverified", err)
	}
	if _, err := w.Verifier.Check(makeShared(5, shareID, 2, "a.md", validKey[:], false)); !errors.Is(err, note.ErrUnknownEpoch) {
		t.Errorf("Check(unknown share epoch) = %v, want ErrUnknownEpoch", err)
	}
	if _, err := w.Verifier.Check(makeShared(6, pulltest.MakeFileID(0x99), 1, "a.md", validKey[:], false)); !errors.Is(err, note.ErrUnknownShare) {
		t.Errorf("Check(unknown share) = %v, want ErrUnknownShare", err)
	}
}
