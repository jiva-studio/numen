package rotatevaultkeys

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type fakeCatalogFormat struct {
	checkErr error
}

func (f *fakeCatalogFormat) CheckEntry(*vaultlink.CatalogEntry) error {
	return f.checkErr
}

func (*fakeCatalogFormat) GetEntryID(entry *vaultlink.CatalogEntry) [32]byte {
	return sha256.Sum256(fmt.Appendf(nil, "id:%d:%x:%x", entry.Version, entry.VaultID, entry.EncryptedBody))
}

func (*fakeCatalogFormat) GetEntryMessage(entry *vaultlink.CatalogEntry) []byte {
	return fmt.Appendf(nil, "msg:%d:%x:%x:%x:%t", entry.Version, entry.PrevHash, entry.VaultID, entry.EncryptedBody, entry.IsCreatingVault)
}

func (*fakeCatalogFormat) EncodeEntry(entry *vaultlink.CatalogEntry) ([]byte, error) {
	return entry.StoredBytes, nil
}

func (*fakeCatalogFormat) VerifySignature(key, signature, message []byte) bool {
	expected := signFakeBytes(key, message)
	return bytes.Equal(signature, expected)
}

func signFakeBytes(key, message []byte) []byte {
	sum := sha512.Sum512(slices.Concat(key, message))
	return sum[:]
}

type fakeCrypto struct {
	sealErr   error
	sealCalls int
	sealFailN int
	openErr   error
}

func (c *fakeCrypto) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	c.sealCalls++
	if c.sealErr != nil && (c.sealFailN == 0 || c.sealCalls == c.sealFailN) {
		return nil, c.sealErr
	}
	tag := sha256.Sum256(dataContext)
	return append(tag[:], plain...), nil
}

func (c *fakeCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	if c.openErr != nil {
		return nil, c.openErr
	}
	if len(sealed) < sha256.Size {
		return nil, errors.New("ciphertext too short")
	}
	tag := sha256.Sum256(dataContext)
	if !bytes.Equal(sealed[:sha256.Size], tag[:]) {
		return nil, errors.New("context mismatch")
	}
	return slices.Clone(sealed[sha256.Size:]), nil
}

type fakeIdentity struct {
	identity session.Identity
	getErr   error
	signErr  error
}

func (i *fakeIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	if i.getErr != nil {
		return session.Identity{}, i.getErr
	}
	return i.identity, nil
}

func (i *fakeIdentity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	if i.signErr != nil {
		return nil, i.signErr
	}
	return signFakeBytes(i.identity.DeviceSignKey, message), nil
}

type fakeChain struct {
	bytes  []byte
	getErr error
	calls  int
}

func (c *fakeChain) GetAccountChain(context.Context) ([]byte, error) {
	c.calls++
	if c.getErr != nil {
		return nil, c.getErr
	}
	return c.bytes, nil
}

func (*fakeChain) SendAccountChain(context.Context) error { return nil }

// fakeCore gives the identity the account keys of the epoch when it takes a chain, or refuses the chain with err.
type fakeCore struct {
	identity *fakeIdentity
	epoch    uint32
	err      error
	adopted  [][]byte
}

func (c *fakeCore) AdoptChain(_ context.Context, chain []byte) error {
	c.adopted = append(c.adopted, chain)
	if c.err != nil {
		return c.err
	}
	c.identity.identity.Chain, c.identity.identity.KeyEpoch = chain, c.epoch
	return nil
}

type fakeHost struct {
	vaults []domain.Vault
	err    error
	calls  int
}

func (h *fakeHost) GetVaults(context.Context) ([]domain.Vault, error) {
	h.calls++
	if h.err != nil {
		return nil, h.err
	}
	return h.vaults, nil
}

func (*fakeHost) GetFiles(domain.VaultID) ports.Files         { return nil }
func (*fakeHost) GetAbsent(domain.VaultID) ports.Absent       { return nil }
func (*fakeHost) GetTransfers(domain.VaultID) ports.Transfers { return nil }
func (*fakeHost) Store(domain.VaultID) ports.Store            { return nil }

type fakeLinks struct {
	links      map[domain.VaultID]vaultlink.Link
	readErr    map[domain.VaultID]error
	updateErr  error
	updateFail int
	updates    int
}

func (l *fakeLinks) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if err := l.readErr[id]; err != nil {
		return vaultlink.Link{}, err
	}
	link, ok := l.links[id]
	if !ok {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (l *fakeLinks) WriteLink(_ context.Context, id domain.VaultID, link vaultlink.Link) error {
	l.links[id] = link
	return nil
}

func (l *fakeLinks) UpdateLink(_ context.Context, id domain.VaultID, change func(*vaultlink.Link) error) error {
	l.updates++
	if l.updateErr != nil && (l.updateFail == 0 || l.updates == l.updateFail) {
		return l.updateErr
	}
	link := l.links[id]
	if err := change(&link); err != nil {
		return err
	}
	l.links[id] = link
	return nil
}

type fakeCatalog struct {
	entries    []*vaultlink.CatalogEntry
	getErr     error
	getCalls   int
	appendErr  error
	appendFn   func(entry *vaultlink.CatalogEntry) (bool, error)
	appended   []*vaultlink.CatalogEntry
	commitSeq  []bool
	appendCall int
}

func (c *fakeCatalog) GetEntries(context.Context) ([]*vaultlink.CatalogEntry, error) {
	c.getCalls++
	if c.getErr != nil {
		return nil, c.getErr
	}
	return slices.Clone(c.entries), nil
}

func (c *fakeCatalog) AppendEntry(_ context.Context, entry *vaultlink.CatalogEntry) (bool, error) {
	c.appendCall++
	if c.appendFn != nil {
		return c.appendFn(entry)
	}
	if c.appendErr != nil {
		return false, c.appendErr
	}
	if len(c.commitSeq) > 0 {
		idx := c.appendCall - 1
		committed := false
		if idx < len(c.commitSeq) {
			committed = c.commitSeq[idx]
		}
		if !committed {
			return false, nil
		}
	}
	c.entries = append(c.entries, entry)
	c.appended = append(c.appended, entry)
	return true, nil
}

type fakeHealth struct {
	reported  []health.Item
	cleared   []string
	reportErr error
	clearErr  error
}

func (h *fakeHealth) Report(_ context.Context, item health.Item) error {
	if h.reportErr != nil {
		return h.reportErr
	}
	h.reported = append(h.reported, item)
	return nil
}

func (h *fakeHealth) Clear(_ context.Context, key string) error {
	if h.clearErr != nil {
		return h.clearErr
	}
	h.cleared = append(h.cleared, key)
	return nil
}

type fakeClock struct {
	now   time.Time
	waits []time.Duration
	onNth func(call int, d time.Duration) error
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) Wait(_ context.Context, d time.Duration) error {
	c.waits = append(c.waits, d)
	if c.onNth != nil {
		return c.onNth(len(c.waits), d)
	}
	return nil
}

type failingReader struct {
	err error
}

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

type rotateFixture struct {
	catalog  *fakeCatalog
	format   *fakeCatalogFormat
	chain    *fakeChain
	crypto   *fakeCrypto
	identity *fakeIdentity
	host     *fakeHost
	links    *fakeLinks
	core     *fakeCore
	random   io.Reader
	remoteID []byte
	key0     []byte
}

func newTestAccountChain(t *testing.T) (chainBytes, deviceSignKey []byte) {
	t.Helper()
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
	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	chain, err := identity.NewChain(recovery, keys, baseTime)
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(recovery, device.Public(), "Laptop", baseTime.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return chain.Bytes(), device.Public().Sign
}

func newRotateFixture(t *testing.T, epoch uint32) *rotateFixture {
	t.Helper()
	chainBytes, signKey := newTestAccountChain(t)
	remoteID := bytes.Repeat([]byte{0x11}, 16)
	key0 := bytes.Repeat([]byte{0x22}, keySize)
	crypto := &fakeCrypto{}
	format := &fakeCatalogFormat{}
	sealedKey0, err := crypto.SealData(t.Context(), vaultlink.GetStateKeyContext(remoteID), key0)
	if err != nil {
		t.Fatal(err)
	}
	f := &rotateFixture{
		catalog: &fakeCatalog{},
		format:  format,
		chain:   &fakeChain{bytes: chainBytes},
		crypto:  crypto,
		identity: &fakeIdentity{
			identity: session.Identity{
				AccountFingerprint: "fp-1",
				DeviceSignKey:      signKey,
				Chain:              chainBytes,
				KeyEpoch:           epoch,
				ChainLength:        2,
				IsRevoked:          false,
			},
		},
		host: &fakeHost{vaults: []domain.Vault{{ID: "v1", Name: "Notes"}}},
		links: &fakeLinks{
			links: map[domain.VaultID]vaultlink.Link{
				"v1": {RemoteVaultID: hex.EncodeToString(remoteID), SealedKey: sealedKey0},
			},
			readErr: map[domain.VaultID]error{},
		},
		random:   bytes.NewReader(bytes.Repeat([]byte{0x77}, 128)),
		remoteID: remoteID,
		key0:     key0,
	}
	f.core = &fakeCore{identity: f.identity, epoch: 1, err: nil, adopted: nil}
	f.addSignedEntry(t, remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: key0}, true)
	return f
}

func (f *rotateFixture) deps() Deps {
	return Deps{
		Catalog:  f.catalog,
		Format:   f.format,
		Bodies:   syncformat.NewCatalogBodies(),
		Chain:    f.chain,
		Crypto:   f.crypto,
		Identity: f.identity,
		Host:     f.host,
		State:    f.links,
		Random:   f.random,
		Core:     f.core,
	}
}

func (f *rotateFixture) addSignedEntry(t *testing.T, vaultID []byte, body vaultlink.CatalogBody, creating bool) *vaultlink.CatalogEntry {
	t.Helper()
	plain, err := syncformat.NewCatalogBodies().EncodeCatalogBody(body)
	if err != nil {
		t.Fatal(err)
	}
	version := uint64(len(f.catalog.entries)) + 1
	var prevHash []byte
	if len(f.catalog.entries) > 0 {
		prev := f.format.GetEntryID(f.catalog.entries[len(f.catalog.entries)-1])
		prevHash = prev[:]
	}
	sealed, err := f.crypto.SealData(t.Context(), vaultlink.GetCatalogContext(vaultID, version), plain)
	if err != nil {
		t.Fatal(err)
	}
	entry := &vaultlink.CatalogEntry{
		Version:         version,
		PrevHash:        prevHash,
		VaultID:         vaultID,
		IsCreatingVault: creating,
		AuthorKey:       f.identity.identity.DeviceSignKey,
		EncryptedBody:   sealed,
	}
	entry.Signature = signFakeBytes(entry.AuthorKey, f.format.GetEntryMessage(entry))
	f.catalog.entries = append(f.catalog.entries, entry)
	return entry
}
