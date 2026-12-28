package share

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

func TestGetShare_ReadsTheStateAndThePhaseOfAFolder(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")
	shareID := []byte{3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3}
	var key0 [32]byte
	key0[0] = 0x99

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
