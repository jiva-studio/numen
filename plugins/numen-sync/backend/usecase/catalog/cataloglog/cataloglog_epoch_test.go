package cataloglog

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type epochChain struct{ stored []byte }

func (c *epochChain) GetAccountChain(context.Context) ([]byte, error) { return c.stored, nil }

func (c *epochChain) SendAccountChain(context.Context) error { return nil }

type epochIdentity struct{ chain []byte }

func (i *epochIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{Chain: i.chain}, nil
}

func (i *epochIdentity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return message, nil
}

// epochCore opens the data of the newest epoch only once it took the chain of the server.
type epochCore struct {
	identity *epochIdentity
	adopted  [][]byte
}

func (c *epochCore) AdoptChain(_ context.Context, chain []byte) error {
	c.adopted = append(c.adopted, chain)
	c.identity.chain = chain
	return nil
}

func (c *epochCore) SealData(_ context.Context, _, plain []byte) ([]byte, error) { return plain, nil }

func (c *epochCore) OpenData(_ context.Context, _, sealed []byte) ([]byte, error) {
	if len(c.adopted) == 0 {
		return nil, session.ErrCannotOpen
	}
	return sealed, nil
}

type epochBodies struct{}

func (epochBodies) EncodeCatalogBody(body vaultlink.CatalogBody) ([]byte, error) {
	return []byte(body.Name), nil
}

func (epochBodies) ParseCatalogBody(plain []byte) (vaultlink.CatalogBody, error) {
	return vaultlink.CatalogBody{LocalID: "", Name: string(plain), Key: nil, Keys: nil, Removed: false}, nil
}

func newEpochChains(t *testing.T) (own, server []byte) {
	t.Helper()
	at := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(recovery, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	longer, err := chain.AppendDevice(recovery, device.Public(), "Second computer", at.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return chain.Bytes(), longer.Bytes()
}

func newEpochLog(t *testing.T, own, server []byte) (*Log, *epochCore) {
	t.Helper()
	id := &epochIdentity{chain: own}
	core := &epochCore{identity: id, adopted: nil}
	return NewLog(Deps{Catalog: nil, Format: nil, Bodies: epochBodies{}, Chain: &epochChain{stored: server}, Crypto: core, Identity: id, Journals: nil, Core: core}), core
}

func TestLog_OpenBodyAdoptsTheServerChainForAnEntryOfANewerEpoch(t *testing.T) {
	t.Parallel()
	own, server := newEpochChains(t)
	log, core := newEpochLog(t, own, server)

	body, err := log.OpenBody(t.Context(), &vaultlink.CatalogEntry{VaultID: []byte("vault"), Version: 2, EncryptedBody: []byte("Test")})
	if err != nil {
		t.Fatalf("OpenBody = %v, want the body once the core took the chain of the server", err)
	}
	if body.Name != "Test" {
		t.Errorf("name = %q, want Test", body.Name)
	}
	if len(core.adopted) != 1 || string(core.adopted[0]) != string(server) {
		t.Errorf("the core took %d chains, want the chain of the server once", len(core.adopted))
	}
}

func TestLog_OpenBodyAdoptsNoChainThatIsNotAhead(t *testing.T) {
	t.Parallel()
	own, _ := newEpochChains(t)
	log, core := newEpochLog(t, own, own)

	_, err := log.OpenBody(t.Context(), &vaultlink.CatalogEntry{VaultID: []byte("vault"), Version: 2, EncryptedBody: []byte("Test")})
	if !errors.Is(err, session.ErrCannotOpen) {
		t.Errorf("OpenBody = %v, want ErrCannotOpen", err)
	}
	if len(core.adopted) != 0 {
		t.Errorf("the core took %d chains, want none: the server is not ahead", len(core.adopted))
	}
}

type listedCatalog struct {
	ports.CatalogAccess
	entries []*vaultlink.CatalogEntry
}

func (c listedCatalog) GetEntries(context.Context) ([]*vaultlink.CatalogEntry, error) {
	return c.entries, nil
}

// signedFormat takes every signature, so a check depends on the author alone.
type signedFormat struct{ vaultlink.CatalogFormat }

func (signedFormat) CheckEntry(*vaultlink.CatalogEntry) error { return nil }

func (signedFormat) GetEntryID(*vaultlink.CatalogEntry) [32]byte { return [32]byte{} }

func (signedFormat) GetEntryMessage(*vaultlink.CatalogEntry) []byte { return nil }

func (signedFormat) VerifySignature(_, _, _ []byte) bool { return true }

func TestLog_ReadVerifiedTrustsADeviceThatOnlyTheChainOfTheServerHas(t *testing.T) {
	t.Parallel()
	own, server := newEpochChains(t)
	chain, err := identity.ParseChain(server)
	if err != nil {
		t.Fatal(err)
	}
	log, _ := newEpochLog(t, own, server)
	log.deps.Format = signedFormat{}
	log.deps.Catalog = listedCatalog{entries: []*vaultlink.CatalogEntry{{
		VaultID: []byte("vault"), Version: 1, AuthorKey: chain.GetRoster().ListActive()[0].Public.Sign, Signature: make([]byte, 64),
	}}}

	entries, err := log.ReadVerified(t.Context())
	if err != nil || len(entries) != 1 {
		t.Errorf("ReadVerified = %d entries, %v, want the entry of the second computer", len(entries), err)
	}
}
