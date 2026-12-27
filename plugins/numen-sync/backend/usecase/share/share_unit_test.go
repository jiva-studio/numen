package share

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
)

func TestWriter_SignAppendChangePhaseAndGetShare(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")
	shareID := []byte{3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3}
	var key0 [32]byte
	key0[0] = 0x99

	t.Run("sign handles folder name, vault root catalog name, PrevHash, and errors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		writer := newWriter(env.deps)
		var prev [32]byte
		prev[0] = 0xab

		// Version 1 with subfolder: PrevHash nil, ShareBody has folder basename, Links not read.
		e1, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{
			Kind: domainshare.LogCreate, VaultID: env.remote, Epoch: 0, Key: key0, Folder: "Work/Specs",
			Body: domainshare.OwnerBody{Folder: "Work/Specs", Key: key0[:]},
		})
		if err != nil {
			t.Fatalf("sign v1 err = %v", err)
		}
		if e1.PrevHash != nil || env.links.readCalls != 0 {
			t.Errorf("v1 PrevHash=%x linkReads=%d, want nil and 0", e1.PrevHash, env.links.readCalls)
		}
		if !domainshare.IsCommittedKey(key0, shareID, 0, e1.KeyCommitment) {
			t.Errorf("v1 KeyCommitment = %x, want the commitment to the key", e1.KeyCommitment)
		}
		body1, err := syncformat.New().OpenBody(key0, shareID, 0, e1.ShareBody)
		if err != nil || body1.Name != "Specs" {
			t.Errorf("ShareBody = (%+v, %v), want Name=Specs", body1, err)
		}

		// Version 2 with root folder "": PrevHash set, ShareBody uses link.CatalogName.
		e2, err := writer.Sign(t.Context(), unitShareVault, shareID, 2, prev, domainshare.LogDraft{
			Kind: domainshare.LogUpdate, VaultID: env.remote, Epoch: 0, Key: key0, Folder: "", Body: domainshare.OwnerBody{Folder: ""},
		})
		if err != nil {
			t.Fatalf("sign v2 err = %v", err)
		}
		if !bytes.Equal(e2.PrevHash, prev[:]) || env.links.readCalls != 1 {
			t.Errorf("v2 PrevHash=%x linkReads=%d, want prev and 1", e2.PrevHash, env.links.readCalls)
		}
		if e2.KeyCommitment != nil {
			t.Errorf("v2 KeyCommitment = %x, want none on an update", e2.KeyCommitment)
		}
		body2, err := syncformat.New().OpenBody(key0, shareID, 0, e2.ShareBody)
		if err != nil || body2.Name != "My Vault" {
			t.Errorf("root ShareBody = (%+v, %v), want Name=My Vault", body2, err)
		}

		// Error paths in sign: SealData, ReadLink for root, SealBody random, GetPublicIdentity, SignAsDevice.
		env.crypto.sealErr = sentinel
		if _, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{Epoch: 0, Key: key0, Folder: "A", Body: domainshare.OwnerBody{Folder: "A"}}); !errors.Is(err, sentinel) {
			t.Fatalf("SealData err = %v, want %v", err, sentinel)
		}
		env.crypto.sealErr = nil

		env.links.readErr = sentinel
		if _, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{Epoch: 0, Key: key0, Folder: "", Body: domainshare.OwnerBody{Folder: ""}}); !errors.Is(err, sentinel) {
			t.Fatalf("getShareName ReadLink err = %v, want %v", err, sentinel)
		}
		env.links.readErr = nil

		env.deps.Read.Random = &limitRandom{remaining: 0, err: sentinel}
		writer = newWriter(env.deps)
		if _, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{Epoch: 0, Key: key0, Folder: "A", Body: domainshare.OwnerBody{Folder: "A"}}); !errors.Is(err, sentinel) {
			t.Fatalf("SealBody random err = %v, want %v", err, sentinel)
		}
		env.deps.Read.Random = rand.Reader
		writer = newWriter(env.deps)

		env.id.idErr = sentinel
		if _, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{Epoch: 0, Key: key0, Folder: "A", Body: domainshare.OwnerBody{Folder: "A"}}); !errors.Is(err, sentinel) {
			t.Fatalf("GetPublicIdentity err = %v, want %v", err, sentinel)
		}
		env.id.idErr = nil

		env.id.signErr = sentinel
		if _, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{Epoch: 0, Key: key0, Folder: "A", Body: domainshare.OwnerBody{Folder: "A"}}); !errors.Is(err, sentinel) {
			t.Fatalf("SignAsDevice err = %v, want %v", err, sentinel)
		}
	})

	t.Run("appendEntry maps ErrReaderNotAdded, other error, uncommitted, and committed", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		writer := newWriter(env.deps)
		entry := &domainshare.LogEntry{ShareRootID: shareID}

		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) {
			return false, fmt.Errorf("wrapped: %w", domainshare.ErrReaderNotAdded)
		}
		if err := writer.Append(t.Context(), entry, nil, 0); !errors.Is(err, domainshare.ErrReaderNotAdded) || err.Error() != domainshare.ErrReaderNotAdded.Error() {
			t.Fatalf("err = %v, want ErrReaderNotAdded without the words of the server", err)
		}

		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, sentinel }
		if err := writer.Append(t.Context(), entry, nil, 0); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}

		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, nil }
		if err := writer.Append(t.Context(), entry, nil, 0); err == nil || errors.Is(err, domainshare.ErrReaderNotAdded) {
			t.Fatalf("err = %v, want the error of an entry another device appended first", err)
		}

		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return true, nil }
		if err := writer.Append(t.Context(), entry, nil, 0); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
	})

	t.Run("change retries on errMoved, returns ErrLogBusy after changeTries, and stops on other errors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		entry := env.makeCreateEntry(t, shareID, "Docs", key0)
		env.shares.summaries = []domainshare.Summary{{ShareRootID: shareID, VaultID: env.remote, HeadVersion: 1}}
		env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}
		writer := newWriter(env.deps)
		at := domainshare.FolderRef{Vault: unitShareVault, Folder: "Docs", Missing: domainshare.ErrNotShared}
		validBuild := func(root domainshare.Root) (domainshare.LogDraft, error) {
			key, _ := root.GetKey()
			return domainshare.LogDraft{Kind: domainshare.LogUpdate, VaultID: nil, Epoch: root.Epoch, Key: key, Folder: root.Folder, Body: domainshare.OwnerBody{Folder: root.Folder}}, nil
		}

		// Succeeds on 3rd attempt.
		env.shares.appendFn = func(call int, got *domainshare.LogEntry) (bool, error) {
			if got.Version != 2 {
				t.Errorf("version = %d, want 2", got.Version)
			}
			return call == 3, nil
		}
		if _, err := writer.Change(t.Context(), at, validBuild); err != nil {
			t.Fatalf("change retry err = %v, want nil", err)
		}
		if env.shares.appendCalls != 3 {
			t.Fatalf("appendCalls = %d, want 3", env.shares.appendCalls)
		}

		// Fails all 3 attempts -> ErrLogBusy.
		env.shares.appendCalls = 0
		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, nil }
		if _, err := writer.Change(t.Context(), at, validBuild); !errors.Is(err, domainshare.ErrLogBusy) {
			t.Fatalf("err = %v, want ErrLogBusy", err)
		}
		if env.shares.appendCalls != changeTries {
			t.Fatalf("appendCalls = %d, want %d", env.shares.appendCalls, changeTries)
		}

		// Non-errMoved error stops immediately without retrying.
		env.shares.appendCalls = 0
		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, sentinel }
		if _, err := writer.Change(t.Context(), at, validBuild); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}
		if env.shares.appendCalls != 1 {
			t.Fatalf("appendCalls = %d, want 1", env.shares.appendCalls)
		}

		// build error stops immediately.
		if _, err := writer.Change(t.Context(), at, func(_ domainshare.Root) (domainshare.LogDraft, error) { return domainshare.LogDraft{}, sentinel }); !errors.Is(err, sentinel) {
			t.Fatalf("build err = %v, want %v", err, sentinel)
		}

		// sign error stops immediately.
		env.shares.appendCalls = 0
		env.id.signErr = sentinel
		if _, err := writer.Change(t.Context(), at, validBuild); !errors.Is(err, sentinel) || env.shares.appendCalls != 0 {
			t.Fatalf("sign err = %v with %d appends, want %v and none", err, env.shares.appendCalls, sentinel)
		}
		env.id.signErr = nil

		// getRoot missing error stops immediately.
		if _, err := writer.Change(t.Context(), domainshare.FolderRef{Vault: unitShareVault, Folder: "Other", Missing: domainshare.ErrNotShared}, validBuild); !errors.Is(err, domainshare.ErrNotShared) {
			t.Fatalf("missing err = %v, want ErrNotShared", err)
		}
	})

	t.Run("setPhase and dropPhase preserve other shares and propagate store errors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		otherHex := hex.EncodeToString([]byte{9, 9, 9, 9})
		env.states.states = []domainshare.Progress{
			{ShareRootID: otherHex, Phase: domainshare.PhaseActive},
			{ShareRootID: hex.EncodeToString(shareID), Phase: domainshare.PhaseCreated},
		}

		if err := setPhase(t.Context(), env.states, unitShareVault, shareID, domainshare.PhaseRewrapped); err != nil {
			t.Fatalf("setPhase err = %v", err)
		}
		if len(env.states.states) != 2 || env.states.states[0].ShareRootID != otherHex || env.states.states[1].Phase != domainshare.PhaseRewrapped {
			t.Fatalf("states after setPhase = %+v", env.states.states)
		}

		if err := dropPhase(t.Context(), env.states, unitShareVault, shareID); err != nil {
			t.Fatalf("dropPhase err = %v", err)
		}
		if len(env.states.states) != 1 || env.states.states[0].ShareRootID != otherHex {
			t.Fatalf("states after dropPhase = %+v", env.states.states)
		}

		env.states.readErr = sentinel
		if err := setPhase(t.Context(), env.states, unitShareVault, shareID, domainshare.PhaseActive); !errors.Is(err, sentinel) {
			t.Fatalf("setPhase readErr = %v", err)
		}
		if err := dropPhase(t.Context(), env.states, unitShareVault, shareID); !errors.Is(err, sentinel) {
			t.Fatalf("dropPhase readErr = %v", err)
		}
	})

	t.Run("GetShare returns StateNotShared, StateCreating, StateActive, and propagates errors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		overview, err := NewGetShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Unshared")
		if err != nil || overview.State != domainshare.StateNotShared || overview.Readers != nil {
			t.Fatalf("unshared got (%+v, %v)", overview, err)
		}

		readerRoot := bytes.Repeat([]byte{0x61}, 32)
		reader := domainshare.Reader{Root: readerRoot, Box: bytes.Repeat([]byte{0x62}, 32), Label: "Alice", Fingerprint: "fp-1"}
		created := env.makeCreateEntry(t, shareID, "Docs", key0)
		added := env.makeNextEntry(t, created, domainshare.LogAddReader, readerRoot, domainshare.OwnerBody{Reader: &reader})
		env.shares.summaries = []domainshare.Summary{{ShareRootID: shareID, VaultID: env.remote, HeadVersion: 2}}
		env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{created, added}
		env.states.states = []domainshare.Progress{{ShareRootID: hex.EncodeToString(shareID), Phase: domainshare.PhaseCreated}}

		overview, err = NewGetShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs")
		if err != nil || overview.State != domainshare.StateCreating || len(overview.Readers) != 1 {
			t.Fatalf("creating got (%+v, %v)", overview, err)
		}

		env.states.states = nil
		overview, err = NewGetShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs")
		if err != nil || overview.State != domainshare.StateActive {
			t.Fatalf("active got (%+v, %v)", overview, err)
		}

		env.links.readErr = vaultlink.ErrNotConnected
		if _, err := NewGetShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, domainshare.ErrNotConnected) {
			t.Fatalf("not connected err = %v, want ErrNotConnected", err)
		}
	})
}

func TestCreateShare_ExecuteAndCreateErrors(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")

	t.Run("creates share, sets PhaseCreated then PhaseRewrapped, and rewraps files under folder", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		fileIn := []byte{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
		fileOut := []byte{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
		revIn := env.makeStoredRevision(t, fileIn, "Docs/readme.md", 1, 0, env.vaultKey0)
		revOut := env.makeStoredRevision(t, fileOut, "Other/note.md", 1, 0, env.vaultKey0)
		env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{revIn, revOut}, HasMore: false}}

		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "/Docs/"); err != nil {
			t.Fatalf("CreateShare err = %v", err)
		}
		if len(env.shares.appended) != 1 || env.shares.appended[0].Kind != domainshare.LogCreate || env.shares.appended[0].Version != 1 {
			t.Fatalf("appended = %+v", env.shares.appended)
		}
		if len(env.revs.batches) != 1 || len(env.revs.batches[0]) != 1 {
			t.Fatalf("batches = %+v, want 1 batch of 1 revision", env.revs.batches)
		}
		committed := env.revs.batches[0][0]
		if !bytes.Equal(committed.FileID, fileIn) || committed.FileVersion != 2 || !bytes.Equal(committed.ParentID, revIn.ID) {
			t.Errorf("committed rev = %+v", committed)
		}
		if len(env.states.states) != 1 || env.states.states[0].Phase != domainshare.PhaseRewrapped {
			t.Errorf("final states = %+v, want PhaseRewrapped", env.states.states)
		}
	})

	t.Run("a failed commit of the rewrap ends with the share in PhaseCreated", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		revision := env.makeStoredRevision(t, bytes.Repeat([]byte{1}, 16), "Docs/readme.md", 1, 0, env.vaultKey0)
		env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{revision}, HasMore: false}}
		env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) { return note.CommitResult{}, sentinel }

		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
			t.Fatalf("CreateShare err = %v, want %v", err, sentinel)
		}
		if len(env.states.states) != 1 || env.states.states[0].Phase != domainshare.PhaseCreated {
			t.Errorf("states = %+v, want PhaseCreated for the next pass to rewrap", env.states.states)
		}
	})

	t.Run("refuses not connected, received, nesting conflict, and read error", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		env.links.readErr = vaultlink.ErrNotConnected
		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, domainshare.ErrNotConnected) {
			t.Fatalf("not connected err = %v", err)
		}

		env.links.readErr = nil
		env.shares.listErr = sentinel
		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
			t.Fatalf("list err = %v", err)
		}

		env.shares.listErr = nil
		env.links.link.Kind = vaultlink.KindReceived
		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, domainshare.ErrReceivedVault) {
			t.Fatalf("received err = %v, want ErrReceivedVault", err)
		}

		env.links.link.Kind = vaultlink.KindOwn
		shareID := []byte{4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4}
		entry := env.makeCreateEntry(t, shareID, "Docs", [32]byte{1})
		env.shares.summaries = []domainshare.Summary{{ShareRootID: shareID, VaultID: env.remote, HeadVersion: 1}}
		env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}

		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs/Sub"); !errors.Is(err, domainshare.ErrInsideShare) {
			t.Fatalf("nested inside err = %v, want ErrInsideShare", err)
		}
		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, ""); !errors.Is(err, domainshare.ErrHoldsShare) {
			t.Fatalf("root holds share err = %v, want ErrHoldsShare", err)
		}
	})

	t.Run("create handles random, sign, setPhase, and append rollback errors", func(t *testing.T) {
		t.Parallel()
		t.Run("random fails on shareID", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.deps.Read.Random = &limitRandom{remaining: 0, err: sentinel}
			if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("random fails on key", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.deps.Read.Random = &limitRandom{remaining: idSize, err: sentinel}
			if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("sign fails", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.id.signErr = sentinel
			if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("setPhase fails before append", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.states.writeErr = sentinel
			if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
			if env.shares.appendCalls != 0 {
				t.Fatalf("appendCalls = %d, want 0", env.shares.appendCalls)
			}
		})

		t.Run("append fails and rolls back phase", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, sentinel }
			if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
			if len(env.states.states) != 0 {
				t.Fatalf("states = %+v, want empty after rollback", env.states.states)
			}
		})

		t.Run("append fails and joins dropPhase error", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			dropErr := errors.New("drop failed")
			env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, sentinel }
			env.states.writeErr = dropErr
			env.states.writeErrAt = 2
			err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs")
			if !errors.Is(err, sentinel) || !errors.Is(err, dropErr) {
				t.Fatalf("err = %v, want joined %v and %v", err, sentinel, dropErr)
			}
		})
	})
}
