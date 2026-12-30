package cataloglog_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog/cataloglog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
)

var errNotExtension = errors.New("the chain does not extend the chain of this device")

// joiningClock joins the restored device to its account at the first wait of the sign-in.
type joiningClock struct {
	join  func()
	waits int
}

func (*joiningClock) Now() time.Time { return stacktest.GetNow() }

func (c *joiningClock) Wait(ctx context.Context, _ time.Duration) error {
	if c.waits++; c.waits == 1 {
		c.join()
	}
	return ctx.Err()
}

// accountServer is the network: it opens a session for a chain that extends the chain of the account, and serves the chain and the
// catalog to a device with a session.
type accountServer struct {
	ports.CatalogAccess
	chain   identity.Chain
	entries []*vaultlink.CatalogEntry
	signIn  *signin.SignIn
}

func (*accountServer) GetChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{ID: []byte("challenge"), Message: []byte("message"), ExpiresAt: stacktest.GetNow().Add(time.Minute)}, nil
}

func (s *accountServer) SignIn(_ context.Context, proof session.Proof) (session.Session, error) {
	presented, err := identity.ParseChain(proof.Chain)
	if err != nil {
		return session.Session{}, err
	}
	if !presented.IsExtensionOf(s.chain) {
		return session.Session{}, session.ChainStaleError{Head: s.chain.Bytes(), Cause: nil}
	}
	s.chain = presented
	return session.Session{Token: "token", ExpiresAt: stacktest.GetNow().Add(time.Hour)}, nil
}

func (s *accountServer) GetAccountChain(ctx context.Context) ([]byte, error) {
	if s.signIn.GetToken() == "" {
		if err := s.signIn.Refresh(ctx, ""); err != nil {
			return nil, err
		}
	}
	return s.chain.Bytes(), nil
}

func (*accountServer) SendAccountChain(context.Context) error { return nil }

func (s *accountServer) GetEntries(context.Context) ([]*vaultlink.CatalogEntry, error) {
	return s.entries, nil
}

type refusingCore struct{}

func (refusingCore) AdoptChain(context.Context, []byte) error { return errNotExtension }

type emptyJournals struct{}

func (emptyJournals) ReadJournal(context.Context, restore.Kind) (restore.Journal, error) {
	return restore.Journal{Kind: restore.KindCatalog, Entries: nil}, nil
}

func (emptyJournals) WriteJournal(context.Context, restore.Journal) error { return nil }

func newCatalogEntry(t *testing.T, author *stacktest.Device, name string) *vaultlink.CatalogEntry {
	t.Helper()
	own, err := author.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	body, err := syncformat.NewCatalogBodies().EncodeCatalogBody(vaultlink.CatalogBody{Name: name, Key: bytes.Repeat([]byte{1}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	entry := &vaultlink.CatalogEntry{Version: 1, VaultID: bytes.Repeat([]byte{0x11}, 16), IsCreatingVault: true, AuthorKey: own.DeviceSignKey}
	if entry.EncryptedBody, err = author.SealData(t.Context(), vaultlink.GetCatalogContext(entry.VaultID, entry.Version), body); err != nil {
		t.Fatal(err)
	}
	if entry.Signature, err = author.SignAsDevice(t.Context(), (cloud.CatalogFormat{}).GetEntryMessage(entry)); err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestLog_ListsTheVaultsOfTheAccountInTheReadThatWaitsForARestoredIdentityToJoinIt(t *testing.T) {
	t.Parallel()
	laptop := stacktest.NewDevice(t)
	phone, join := laptop.RestoreDevice(t)
	_, chain := laptop.GetIdentity()
	server := &accountServer{chain: chain, entries: []*vaultlink.CatalogEntry{newCatalogEntry(t, laptop, "Recipes")}}
	clock := &joiningClock{join: join}
	server.signIn = signin.NewSignIn(signin.Deps{Identity: phone, Server: server, Clock: clock, Chains: refusingCore{}})
	log := cataloglog.NewLog(cataloglog.Deps{
		Catalog: server, Format: cloud.CatalogFormat{}, Bodies: syncformat.NewCatalogBodies(), Chain: server, Crypto: phone, Identity: phone,
		Journals: emptyJournals{}, Core: refusingCore{},
	})

	vaults, err := log.ListVaults(t.Context())

	if err != nil || len(vaults) != 1 || vaults[0].Body.Name != "Recipes" {
		t.Errorf("ListVaults = (%+v, %v), want the vault Recipes", vaults, err)
	}
	if clock.waits == 0 {
		t.Error("the sign-in did not wait for the join")
	}
}
