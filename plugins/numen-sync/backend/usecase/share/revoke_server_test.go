package share_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/boundarytest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/receive"
)

const copied domain.VaultID = "Copy"

// revokeWorld is a share of the folder that the first computer made, and a second computer of the same account that revoked the first
// with the boundaries of the catalog and of the share log.
type revokeWorld struct {
	server *stacktest.Server
	clock  *stacktest.Clock
	first  *synctest.Computer
	second *synctest.Computer
}

func newRevokeWorld(t *testing.T) *revokeWorld {
	t.Helper()
	return newRevokeWorldAt(t, 0)
}

func newRevokeWorldAt(t *testing.T, boundaryAhead uint64) *revokeWorld {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	first := synctest.NewFirstComputer(t, server, clock, string(owned), words)
	first.Connect(t, owned)
	if err := first.CreateShare(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
	second := synctest.NewSecondComputer(t, server, clock, string(copied), words, first)
	second.ConnectExisting(t, copied, first.Link(t, owned).RemoteVaultID)
	roots, err := second.ShareDeps().Reader.Execute(t.Context(), copied)
	if err != nil || len(roots) != 1 {
		t.Fatalf("shares = %+v, error = %v, want the share of the first computer", roots, err)
	}
	head := identity.LogPosition{Log: syncprotocol.GetShareLogID(roots[0].ID), Version: roots[0].Version + boundaryAhead, Hash: roots[0].HeadID}
	boundarytest.RevokeWithBoundaries(t, words, first, []identity.LogPosition{boundarytest.GetCatalogBoundary(t, second), head}, second)
	return &revokeWorld{server: server, clock: clock, first: first, second: second}
}

func (w *revokeWorld) invite(t *testing.T, by *synctest.Computer, vault domain.VaultID, label string) (*synctest.Computer, synctest.ShareInvitation) {
	t.Helper()
	reader := synctest.NewReaderComputer(t, w.server, w.clock, label)
	code, err := reader.GetReaderCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := by.AddReader(t.Context(), vault, folder, code.Code, label, false)
	if err != nil {
		t.Fatal(err)
	}
	return reader, invitation
}

// servedChain is the share log of the server with the owner chain that holds the revoke, as a server that stores the revoke serves it.
type servedChain struct {
	ports.ShareReader

	chain []byte
}

func (s servedChain) GetLog(ctx context.Context, shareID []byte, sinceVersion uint64) (share.LogPage, error) {
	page, err := s.ShareReader.GetLog(ctx, shareID, sinceVersion)
	page.OwnerChain = s.chain
	return page, err
}

func (w *revokeWorld) accept(t *testing.T, reader *synctest.Computer, text string) (receive.AcceptedShare, error) {
	t.Helper()
	owner, err := w.second.Account.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	group := reader.SyncDeps().ReceivedShares
	group.Shares = servedChain{ShareReader: group.Shares, chain: owner.Chain}
	return receive.NewAcceptInvitation(group.NewReceiveDeps()).Execute(t.Context(), text)
}

func TestGetShare_ReadsAShareWhoseHeadAComputerRevokedAtItsBoundaryWrote(t *testing.T) {
	w := newRevokeWorld(t)

	state, err := w.second.GetShare(t.Context(), copied, folder)

	if err != nil || state.State != "active" {
		t.Errorf("share = %+v, error = %v, want the active share of the revoked computer", state, err)
	}
}

func TestGetShare_RefusesAHeadOfTheRevokedComputerBelowItsBoundary(t *testing.T) {
	w := newRevokeWorldAt(t, 1)

	_, err := w.second.GetShare(t.Context(), copied, folder)

	if err == nil {
		t.Error("the share whose head the revoked computer wrote below its boundary is read, want it refused")
	}
}

func TestAddReader_AddsAReaderWhoReadsTheFolderToAShareOfAComputerRevokedWithItsBoundary(t *testing.T) {
	w := newRevokeWorld(t)
	w.second.WriteNote(copied, "Food/Soup.md", "carrots")
	if err := w.second.Sync(t.Context(), copied); err != nil {
		t.Fatalf("pass of the second computer: %v", err)
	}
	reader, invitation := w.invite(t, w.second, copied, "Anna")

	received, err := w.accept(t, reader, invitation.Text)

	if err != nil {
		t.Fatalf("accept: %v, want the reader to follow the share log the revoked computer began", err)
	}
	if got, ok := reader.ReadNote(received.VaultID, "Soup.md"); !ok || got != "carrots" {
		t.Errorf("Soup.md on the reader = %q (%v), want carrots", got, ok)
	}
}

func TestGetShare_RefusesAHeadTheRevokedComputerWrotePastItsBoundary(t *testing.T) {
	w := newRevokeWorld(t)
	w.invite(t, w.first, owned, "Bob")

	_, err := w.second.GetShare(t.Context(), copied, folder)

	if err == nil {
		t.Error("the share whose head the revoked computer signed after its boundary is read, want it refused")
	}
}

func TestAcceptInvitation_RefusesALogWithAnEntryTheRevokedComputerWrotePastItsBoundary(t *testing.T) {
	w := newRevokeWorld(t)
	reader, invitation := w.invite(t, w.first, owned, "Anna")

	_, err := w.accept(t, reader, invitation.Text)

	if !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog for the entry the revoked computer signed after its boundary", err)
	}
}
