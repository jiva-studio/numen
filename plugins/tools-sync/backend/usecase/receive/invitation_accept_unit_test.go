package receive

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/receivetest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareapply"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/sharepull"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareverify"
)

func TestAcceptInvitation_ReceivesNewShareAndRunsFirstPass(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	h := newInvitationHarness(t, "Team/Docs")
	h.folders.folder = ports.ReceivedFolder{Path: "/vaults/Team_Docs", Name: "Team_Docs"}
	h.vaults.added = domain.Vault{ID: "vault-42", Name: "Team_Docs", Path: "/vaults/Team_Docs"}

	accepted, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if accepted.VaultID != "vault-42" || accepted.Name != "Team_Docs" {
		t.Fatalf("accepted = %+v, want VaultID=vault-42 Name=Team_Docs", accepted)
	}
	if len(h.folders.gotNames) != 1 || h.folders.gotNames[0] != "Team_Docs" {
		t.Fatalf("folder names = %v, want [Team_Docs]", h.folders.gotNames)
	}
	if h.vaults.gotPath != "/vaults/Team_Docs" || h.vaults.gotName != "Team_Docs" || h.vaults.gotManagedBy != domainshare.PluginID {
		t.Fatalf("AddManagedVault got (%q, %q, %q)", h.vaults.gotPath, h.vaults.gotName, h.vaults.gotManagedBy)
	}
	if len(h.locker.locked) != 1 || h.locker.locked[0] != "vault-42" || len(h.locker.unlocked) != 1 || h.locker.unlocked[0] != "vault-42" {
		t.Fatalf("locker locked=%v unlocked=%v", h.locker.locked, h.locker.unlocked)
	}
	if h.links.writeCalls != 1 {
		t.Fatalf("link writeCalls = %d, want 1", h.links.writeCalls)
	}
	link, ok := h.links.byVault["vault-42"]
	if !ok || link.Kind != vaultlink.KindReceived || link.Received == nil {
		t.Fatalf("written link = %+v", link)
	}
	if link.CatalogName != "Team/Docs" || link.ServerSeq != 0 {
		t.Fatalf("link CatalogName=%q ServerSeq=%d", link.CatalogName, link.ServerSeq)
	}
	rec := link.Received
	wantHeadID := h.logFormat.GetEntryID(h.shares.logEntries[1])
	if rec.ShareRootID != hex.EncodeToString(h.shareID) ||
		!bytes.Equal(rec.OwnerRoot, h.owner.Chain.Root().Sign) ||
		!bytes.Equal(rec.OwnerChain, h.owner.Chain.Bytes()) ||
		rec.ServerVersion != 2 ||
		!bytes.Equal(rec.HeadID, wantHeadID[:]) ||
		!bytes.Equal(rec.VaultID, h.vaultID) ||
		rec.Epoch != 0 ||
		rec.Name != "Team/Docs" ||
		rec.IsEnded {
		t.Fatalf("unexpected ShareRecord: %+v", rec)
	}
	if !bytes.Equal(h.crypto.LastCtx, vaultlink.GetStateKeyContext(h.shareID)) {
		t.Fatalf("crypto context mismatch")
	}
	if h.statuses.writeCalls != 1 {
		t.Fatalf("status writeCalls = %d, want 1", h.statuses.writeCalls)
	}
	st := h.statuses.byVault["vault-42"]
	if !st.LastSyncedAt.Equal(h.clock.now) || st.ConflictCount != 0 {
		t.Fatalf("status = %+v, want LastSyncedAt=%v ConflictCount=0", st, h.clock.now)
	}
}

func TestAcceptInvitation_ValidationAndReceiveErrorPaths(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	t.Run("open error", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, "bad")
		if !errors.Is(err, domainshare.ErrBadCode) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrBadCode)
		}
	})

	t.Run("findReceivedLink error", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.host.vaultsErr = errInvHost
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvHost) {
			t.Fatalf("err = %v, want %v", err, errInvHost)
		}
	})

	t.Run("already received active share returns ErrAlreadyReceived", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.host.vaults = []domain.Vault{{ID: "v1", Name: "Docs"}}
		h.links.byVault["v1"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   h.owner.Chain.Root().Sign,
				IsEnded:     false,
			},
		}
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrAlreadyReceived) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrAlreadyReceived)
		}
	})

	t.Run("existing link with different owner returns ErrOwnerChanged", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		otherOwner := receivetest.NewPerson(t)
		h.host.vaults = []domain.Vault{{ID: "v1", Name: "Docs"}}
		h.links.byVault["v1"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   otherOwner.Chain.Root().Sign,
				IsEnded:     true,
			},
		}
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrOwnerChanged) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrOwnerChanged)
		}
	})

	t.Run("follow error stops before folder creation", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.shares.logErr = domainshare.ErrNoShare
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrUnknownShare) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrUnknownShare)
		}
		if len(h.folders.gotNames) != 0 {
			t.Fatalf("expected no folder creation on follow error")
		}
	})

	t.Run("MakeReceivedFolder error", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.folders.err = errInvFolder
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvFolder) {
			t.Fatalf("err = %v, want %v", err, errInvFolder)
		}
		if h.vaults.addCalls != 0 {
			t.Fatalf("expected no AddManagedVault call")
		}
	})

	t.Run("AddManagedVault error", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.addErr = errInvVaultAdd
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvVaultAdd) {
			t.Fatalf("err = %v, want %v", err, errInvVaultAdd)
		}
	})

	t.Run("LockVault error drops vault using uncanceled context", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-drop", Name: "Docs"}
		h.locker.lockErr = errInvLock

		canceledCtx, cancel := context.WithCancel(ctx)
		cancel()
		_, err := NewAcceptInvitation(h.deps).Execute(canceledCtx, h.invitationText())
		if !errors.Is(err, errInvLock) {
			t.Fatalf("err = %v, want %v", err, errInvLock)
		}
		if len(h.vaults.removed) != 1 || h.vaults.removed[0] != "v-drop" {
			t.Fatalf("removed = %v, want [v-drop]", h.vaults.removed)
		}
		if h.vaults.removeCtxErr != nil {
			t.Fatalf("RemoveVault received canceled ctx: %v", h.vaults.removeCtxErr)
		}
	})

	t.Run("LockVault error joins RemoveVault error", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-drop", Name: "Docs"}
		h.locker.lockErr = errInvLock
		h.vaults.removeErr = errInvVaultRm

		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvLock) || !errors.Is(err, errInvVaultRm) {
			t.Fatalf("err = %v, want joined lock and remove errors", err)
		}
		if !strings.Contains(err.Error(), "remove the vault of the share") {
			t.Fatalf("err = %q, want remove vault context", err.Error())
		}
	})

	t.Run("SealData error drops vault and unlocks", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-seal", Name: "Docs"}
		h.crypto.SealErr = errInvSeal

		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvSeal) || !strings.Contains(err.Error(), "seal the keys of the share") {
			t.Fatalf("err = %v, want wrapped %v", err, errInvSeal)
		}
		if len(h.vaults.removed) != 1 || h.vaults.removed[0] != "v-seal" {
			t.Fatalf("removed = %v, want [v-seal]", h.vaults.removed)
		}
		if len(h.locker.unlocked) != 1 {
			t.Fatalf("expected vault unlock on seal error")
		}
	})

	t.Run("WriteLink error drops vault and unlocks", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-write", Name: "Docs"}
		h.links.writeErr = errInvLink

		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvLink) {
			t.Fatalf("err = %v, want %v", err, errInvLink)
		}
		if len(h.vaults.removed) != 1 || h.vaults.removed[0] != "v-write" {
			t.Fatalf("removed = %v, want [v-write]", h.vaults.removed)
		}
		if len(h.locker.unlocked) != 1 {
			t.Fatalf("expected vault unlock on WriteLink error")
		}
	})

	t.Run("first pass pull error does not drop vault and skips status write", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-pull", Name: "Docs"}
		h.shares.pageErr = errInvPage

		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvPage) {
			t.Fatalf("err = %v, want %v", err, errInvPage)
		}
		if len(h.vaults.removed) != 0 {
			t.Fatalf("unexpected RemoveVault after pull error: %v", h.vaults.removed)
		}
		if h.statuses.writeCalls != 0 {
			t.Fatalf("status writeCalls = %d, want 0", h.statuses.writeCalls)
		}
	})

	t.Run("first pass WriteStatus error propagates", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-status", Name: "Docs"}
		h.statuses.writeErr = errInvStatus

		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvStatus) {
			t.Fatalf("err = %v, want %v", err, errInvStatus)
		}
	})
}

func TestAcceptInvitation_RejoinsEndedSharePreservingHistoryAndResettingServerSeq(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	h := newInvitationHarness(t, "Rejoined/Docs")
	// Log: create (1) -> add reader (2) -> remove reader (3) -> re-add reader at epoch 1 (4).
	var epochKey1 [32]byte
	for i := range epochKey1 {
		epochKey1[i] = byte(i + 50)
	}
	removeEntry := makeInvRemoveReaderEntry(h.logFormat, h.shares.logEntries[1], 1, epochKey1, h.reader.Chain.Root().Sign, h.owner.Device.Public().Sign)
	reAddEntry := makeInvAddReaderEntry(t, h.logFormat, removeEntry, 1, epochKey1, h.reader.Chain.Root().Sign, h.owner.Device.Public().Sign, "Rejoined/Docs")
	h.shares.logEntries = append(h.shares.logEntries, removeEntry, reAddEntry)
	h.shares.logSeal = newInvSeal(1, epochKey1)

	priorSeen := map[string]vaultlink.SeenRevision{
		"file-1": {RevID: []byte("rev-1"), Version: 7},
	}
	h.host.vaults = []domain.Vault{{ID: "v-rejoin", Name: "OldName"}}
	h.links.byVault["v-rejoin"] = vaultlink.Link{
		Kind:        vaultlink.KindReceived,
		CatalogName: "OldName",
		ServerSeq:   42,
		Received: &vaultlink.ShareRecord{
			ShareRootID: hex.EncodeToString(h.shareID),
			OwnerRoot:   h.owner.Chain.Root().Sign,
			Name:        "OldName",
			IsEnded:     true,
			Seen:        priorSeen,
		},
	}

	accepted, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if accepted.VaultID != "v-rejoin" || accepted.Name != "Rejoined_Docs" {
		t.Fatalf("accepted = %+v, want VaultID=v-rejoin Name=Rejoined_Docs", accepted)
	}
	if h.vaults.addCalls != 0 || len(h.folders.gotNames) != 0 {
		t.Fatalf("rejoin must not create folder or vault: addCalls=%d folders=%d", h.vaults.addCalls, len(h.folders.gotNames))
	}
	if len(h.locker.locked) != 1 || len(h.locker.unlocked) != 1 {
		t.Fatalf("locker locked=%v unlocked=%v", h.locker.locked, h.locker.unlocked)
	}
	if len(h.shares.pageSinces) == 0 || h.shares.pageSinces[0] != 0 {
		t.Fatalf("pageSinces = %v, want first pull from ServerSeq 0", h.shares.pageSinces)
	}
	updated := h.links.byVault["v-rejoin"]
	if updated.CatalogName != "Rejoined/Docs" || updated.ServerSeq != 0 || updated.Received.IsEnded {
		t.Fatalf("updated link = %+v", updated)
	}
	if updated.Received.ServerVersion != 4 || updated.Received.Epoch != 1 {
		t.Fatalf("ServerVersion=%d Epoch=%d, want 4 and 1", updated.Received.ServerVersion, updated.Received.Epoch)
	}
	if gotSeen, ok := updated.Received.Seen["file-1"]; !ok || gotSeen.Version != 7 || !bytes.Equal(gotSeen.RevID, []byte("rev-1")) {
		t.Fatalf("Seen not preserved: %+v", updated.Received.Seen)
	}
	if h.statuses.writeCalls != 1 {
		t.Fatalf("status writeCalls = %d, want 1", h.statuses.writeCalls)
	}
}

func TestAcceptInvitation_RejoinErrorPathsAndNilFreshReceived(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	setupEnded := func(t *testing.T) *invitationHarness {
		t.Helper()
		h := newInvitationHarness(t, "RejoinDocs")
		h.host.vaults = []domain.Vault{{ID: "v-rejoin", Name: "RejoinDocs"}}
		h.links.byVault["v-rejoin"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   h.owner.Chain.Root().Sign,
				IsEnded:     true,
			},
		}
		return h
	}

	t.Run("LockVault error", func(t *testing.T) {
		h := setupEnded(t)
		h.locker.lockErr = errInvLock
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvLock) {
			t.Fatalf("err = %v, want %v", err, errInvLock)
		}
		if h.links.updateCalls != 0 {
			t.Fatalf("updateCalls = %d, want 0", h.links.updateCalls)
		}
	})

	t.Run("UpdateLink error", func(t *testing.T) {
		h := setupEnded(t)
		h.links.updateErr = errInvLink
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvLink) {
			t.Fatalf("err = %v, want %v", err, errInvLink)
		}
		if len(h.locker.unlocked) != 1 {
			t.Fatalf("expected unlock after UpdateLink error")
		}
	})

	t.Run("SealData error inside UpdateLink", func(t *testing.T) {
		h := setupEnded(t)
		h.crypto.SealErr = errInvSeal
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvSeal) {
			t.Fatalf("err = %v, want %v", err, errInvSeal)
		}
		if len(h.locker.unlocked) != 1 {
			t.Fatalf("expected unlock after SealData error")
		}
	})

	t.Run("first pass error during rejoin", func(t *testing.T) {
		h := setupEnded(t)
		h.shares.pageErr = errInvPage
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvPage) {
			t.Fatalf("err = %v, want %v", err, errInvPage)
		}
	})

	t.Run("joinAgain handles nil fresh.Received inside UpdateLink", func(t *testing.T) {
		h := setupEnded(t)
		uc := NewAcceptInvitation(h.deps)
		o, err := h.deps.Invitations.Open(ctx, h.invitationText())
		if err != nil {
			t.Fatal(err)
		}
		read, err := h.deps.Invitations.Follow(ctx, o)
		if err != nil {
			t.Fatal(err)
		}
		// Replace stored link with Received == nil before joinAgain calls UpdateLink.
		h.links.byVault["v-rejoin"] = vaultlink.Link{Kind: vaultlink.KindReceived, Received: nil}
		o.VaultID = "v-rejoin"
		accepted, err := uc.joinAgain(ctx, o, read)
		if err != nil {
			t.Fatalf("joinAgain: %v", err)
		}
		if accepted.VaultID != "v-rejoin" || h.links.byVault["v-rejoin"].Received == nil || h.links.byVault["v-rejoin"].Received.Seen != nil {
			t.Fatalf("unexpected rejoin result: accepted=%+v link=%+v", accepted, h.links.byVault["v-rejoin"])
		}
	})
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

func (r shareRuns) Build(state sharepull.RunState) sharepull.Applier {
	verifier := shareverify.NewVerifier(r.format, syncformat.New(), shareverify.Share{
		RootID: state.ShareRootID, VaultID: state.Received.VaultID, Epoch: state.Received.Epoch, Authors: state.Authors, Keys: state.Keys,
	})
	return shareapply.NewApplier(
		shareapply.Deps{Files: r.host.GetFiles(state.VaultID), Notes: r.notes, Blobs: r.shares, Opener: r.opener, Records: r.records},
		shareapply.Target{VaultID: state.VaultID, ShareRootID: state.ShareRootID, Received: state.Received}, verifier, state.Records, state.Progress,
	)
}
