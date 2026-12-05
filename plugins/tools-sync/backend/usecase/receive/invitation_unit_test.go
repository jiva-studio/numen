package receive

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/receivetest"
)

func TestReadInvitation_RejectsBadInvitationAndWrongAccount(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	t.Run("malformed invitation text", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		_, err := NewReadInvitation(h.deps).Execute(ctx, "not-an-invitation")
		if !errors.Is(err, domainshare.ErrBadCode) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrBadCode)
		}
	})

	t.Run("identity lookup fails", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		h.identity.Err = errInvIdentity
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvIdentity) {
			t.Fatalf("err = %v, want %v", err, errInvIdentity)
		}
	})

	t.Run("own chain malformed", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		h.identity.Pub.Chain = []byte("bad-own-chain")
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if err == nil {
			t.Fatal("expected error for malformed own chain")
		}
	})

	t.Run("invitation for another reader", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		stranger := receivetest.NewPerson(t)
		text := domainshare.NewInvitation(domainshare.Invitation{
			ShareRootID:       h.shareID,
			ReaderFingerprint: stranger.Chain.Root().Fingerprint(),
			OwnerChain:        h.owner.Chain.Bytes(),
		})
		_, err := NewReadInvitation(h.deps).Execute(ctx, text)
		if !errors.Is(err, domainshare.ErrNotForThisAccount) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrNotForThisAccount)
		}
	})

	t.Run("owner chain in invitation malformed", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		text := domainshare.NewInvitation(domainshare.Invitation{
			ShareRootID:       h.shareID,
			ReaderFingerprint: h.reader.Chain.Root().Fingerprint(),
			OwnerChain:        []byte("corrupt-owner-chain"),
		})
		_, err := NewReadInvitation(h.deps).Execute(ctx, text)
		if !errors.Is(err, domainshare.ErrBadCode) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrBadCode)
		}
	})
}

func TestReadInvitation_HandlesFindReceivedLinkAndFollowErrors(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	t.Run("GetVaults fails", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		h.host.vaultsErr = errInvHost
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvHost) {
			t.Fatalf("err = %v, want %v", err, errInvHost)
		}
	})

	t.Run("ReadLink unexpected error fails", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		h.host.vaults = []domain.Vault{{ID: "v1", Name: "One"}}
		h.links.readErr["v1"] = errInvLink
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvLink) {
			t.Fatalf("err = %v, want %v", err, errInvLink)
		}
	})

	t.Run("owner root mismatch on existing received link", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		otherOwner := receivetest.NewPerson(t)
		h.host.vaults = []domain.Vault{{ID: "v1", Name: "One"}}
		h.links.byVault["v1"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   otherOwner.Chain.Root().Sign,
			},
		}
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrOwnerChanged) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrOwnerChanged)
		}
	})

	t.Run("GetLog ErrNoShare maps to ErrUnknownShare", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		h.shares.logErr = domainshare.ErrNoShare
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrUnknownShare) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrUnknownShare)
		}
		if len(h.shares.logSinceCalls) != 1 || h.shares.logSinceCalls[0] != 0 {
			t.Fatalf("logSinceCalls = %v, want [0]", h.shares.logSinceCalls)
		}
		if len(h.shares.logShareIDs) != 1 || !bytes.Equal(h.shares.logShareIDs[0], h.shareID) {
			t.Fatalf("logShareIDs mismatch")
		}
	})

	t.Run("GetLog other error propagates", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		h.shares.logErr = errInvShare
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvShare) {
			t.Fatalf("err = %v, want %v", err, errInvShare)
		}
	})

	t.Run("shorter server owner chain is refused", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		// Extend owner chain in invitation while server returns the shorter original chain.
		secondDev := receivetest.NewPerson(t).Device
		at := time.Date(2026, time.November, 24, 13, 0, 0, 0, time.UTC)
		longerChain, err := h.owner.Chain.AppendDevice(h.owner.Device, secondDev.Public(), "tablet", at)
		if err != nil {
			t.Fatal(err)
		}
		text := domainshare.NewInvitation(domainshare.Invitation{
			ShareRootID:       h.shareID,
			ReaderFingerprint: h.reader.Chain.Root().Fingerprint(),
			OwnerChain:        longerChain.Bytes(),
		})
		_, err = NewReadInvitation(h.deps).Execute(ctx, text)
		if !errors.Is(err, trust.ErrChainRolledBack) {
			t.Fatalf("err = %v, want %v", err, trust.ErrChainRolledBack)
		}
	})

	t.Run("untrusted server owner chain fails", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		otherOwner := receivetest.NewPerson(t)
		h.shares.logChain = otherOwner.Chain.Bytes()
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if err == nil {
			t.Fatal("expected error when server chain belongs to another owner")
		}
	})

	t.Run("follower error propagates", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		h.box.Err = errInvSeal
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrDamagedLog) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrDamagedLog)
		}
	})

	t.Run("unreceived ended share returns ErrEnded", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		removeEntry := makeInvRemoveReaderEntry(h.logFormat, h.shares.logEntries[1], 1, [32]byte{}, h.reader.Chain.Root().Sign, h.owner.Device.Public().Sign)
		h.shares.logEntries = append(h.shares.logEntries, removeEntry)
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrEnded) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrEnded)
		}
	})

	t.Run("log where reader was never added returns ErrUnknownShare", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		h.shares.logEntries = h.shares.logEntries[:1]
		_, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrUnknownShare) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrUnknownShare)
		}
	})
}

func TestReadInvitation_PreviewsNewExistingAndEndedShares(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	t.Run("fresh share cleans name and skips unrelated vaults", func(t *testing.T) {
		h := newInvitationHarness(t, "Team/Notes:2026")
		otherShareID := bytes.Repeat([]byte{0x99}, 16)
		h.host.vaults = []domain.Vault{
			{ID: "v-unconnected", Name: "Local"},
			{ID: "v-own", Name: "Own"},
			{ID: "v-other-share", Name: "Other"},
		}
		h.links.byVault["v-own"] = vaultlink.Link{Kind: "own"}
		h.links.byVault["v-other-share"] = vaultlink.Link{
			Kind:     vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{ShareRootID: hex.EncodeToString(otherShareID)},
		}

		preview, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if preview.ShareName != "Team_Notes_2026" {
			t.Fatalf("ShareName = %q, want %q", preview.ShareName, "Team_Notes_2026")
		}
		if preview.OwnerFingerprint != h.owner.Chain.Root().Fingerprint().String() {
			t.Fatalf("OwnerFingerprint = %q, want %q", preview.OwnerFingerprint, h.owner.Chain.Root().Fingerprint().String())
		}
		if !preview.IsForThisAccount || preview.IsReceived {
			t.Fatalf("preview = %+v, want IsForThisAccount=true IsReceived=false", preview)
		}
	})

	t.Run("already received active share reports IsReceived true", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		h.host.vaults = []domain.Vault{{ID: "v1", Name: "Recipes"}}
		h.links.byVault["v1"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   h.owner.Chain.Root().Sign,
				Name:        "StoredName",
				IsEnded:     false,
			},
		}

		preview, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if !preview.IsReceived || preview.ShareName != "Recipes" {
			t.Fatalf("preview = %+v, want IsReceived=true ShareName=Recipes", preview)
		}
	})

	t.Run("received ended share with ended log falls back to stored link name", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		removeEntry := makeInvRemoveReaderEntry(h.logFormat, h.shares.logEntries[1], 1, [32]byte{}, h.reader.Chain.Root().Sign, h.owner.Device.Public().Sign)
		h.shares.logEntries = append(h.shares.logEntries, removeEntry)

		h.host.vaults = []domain.Vault{{ID: "v1", Name: "Recipes"}}
		h.links.byVault["v1"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   h.owner.Chain.Root().Sign,
				Name:        "Fallback/Name",
				IsEnded:     true,
			},
		}

		preview, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if preview.IsReceived || preview.ShareName != "Fallback_Name" {
			t.Fatalf("preview = %+v, want IsReceived=false ShareName=Fallback_Name", preview)
		}
	})

	t.Run("received active share with ended log keeps IsReceived true and uses fallback name", func(t *testing.T) {
		h := newInvitationHarness(t, "Recipes")
		removeEntry := makeInvRemoveReaderEntry(h.logFormat, h.shares.logEntries[1], 1, [32]byte{}, h.reader.Chain.Root().Sign, h.owner.Device.Public().Sign)
		h.shares.logEntries = append(h.shares.logEntries, removeEntry)

		h.host.vaults = []domain.Vault{{ID: "v1", Name: "Recipes"}}
		h.links.byVault["v1"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   h.owner.Chain.Root().Sign,
				Name:        "StoredRecipes",
				IsEnded:     false,
			},
		}

		preview, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if !preview.IsReceived || preview.ShareName != "StoredRecipes" {
			t.Fatalf("preview = %+v, want IsReceived=true ShareName=StoredRecipes", preview)
		}
	})

	t.Run("received share with empty log name falls back to link name", func(t *testing.T) {
		h := newInvitationHarness(t, "")
		h.host.vaults = []domain.Vault{{ID: "v1", Name: "Stored"}}
		h.links.byVault["v1"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   h.owner.Chain.Root().Sign,
				Name:        "SavedName",
				IsEnded:     true,
			},
		}

		preview, err := NewReadInvitation(h.deps).Execute(ctx, h.invitationText())
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if preview.ShareName != "SavedName" || preview.IsReceived {
			t.Fatalf("preview = %+v, want ShareName=SavedName IsReceived=false", preview)
		}
	})
}
