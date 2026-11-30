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
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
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

func (*fakeChain) AppendChain(_ context.Context, chain []byte) ([]byte, error) { return chain, nil }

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
	f.addSignedEntry(t, remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: key0}, true)
	return f
}

func (f *rotateFixture) deps() Deps {
	return Deps{
		Catalog:  f.catalog,
		Format:   f.format,
		Chain:    f.chain,
		Crypto:   f.crypto,
		Identity: f.identity,
		Host:     f.host,
		State:    f.links,
		Random:   f.random,
	}
}

func (f *rotateFixture) addSignedEntry(t *testing.T, vaultID []byte, body vaultlink.CatalogBody, creating bool) *vaultlink.CatalogEntry {
	t.Helper()
	plain, err := body.Encode()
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

func TestExecute_SkipsWhenIdentityUnavailableEpochZeroOrRevoked(t *testing.T) {
	t.Parallel()

	t.Run("identity error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("no identity service")
		f.identity.getErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if !errors.Is(err, wantErr) || rotated != 0 || f.host.calls != 0 {
			t.Fatalf("got (%d, %v), host calls = %d, want (0, %v) and 0 host calls", rotated, err, f.host.calls, wantErr)
		}
	})

	t.Run("epoch zero", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 0)

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 0 || f.host.calls != 0 {
			t.Fatalf("got (%d, %v), host calls = %d, want (0, nil) and 0 host calls", rotated, err, f.host.calls)
		}
	})

	t.Run("revoked device", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 2)
		f.identity.identity.IsRevoked = true

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 0 || f.host.calls != 0 {
			t.Fatalf("got (%d, %v), host calls = %d, want (0, nil) and 0 host calls", rotated, err, f.host.calls)
		}
	})
}

func TestExecute_ReturnsErrorWhenHostGetVaultsFails(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	wantErr := errors.New("host down")
	f.host.err = wantErr

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if !errors.Is(err, wantErr) || rotated != 0 {
		t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
	}
}

func TestExecute_RotatesConnectedVaultsAndSkipsUnconnectedOrUpToDate(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 2)
	remote2 := bytes.Repeat([]byte{0x22}, 16)
	remote3 := bytes.Repeat([]byte{0x33}, 16)
	sealed2, err := f.crypto.SealData(t.Context(), vaultlink.GetStateKeyContext(remote2), f.key0)
	if err != nil {
		t.Fatal(err)
	}
	sealed3, err := f.crypto.SealData(t.Context(), vaultlink.GetStateKeyContext(remote3), f.key0)
	if err != nil {
		t.Fatal(err)
	}
	sealed3Epoch2, err := f.crypto.SealData(t.Context(), vaultlink.GetEpochKeyContext(remote3, 2), bytes.Repeat([]byte{0x44}, keySize))
	if err != nil {
		t.Fatal(err)
	}
	f.host.vaults = []domain.Vault{
		{ID: "v1", Name: "Notes"},
		{ID: "unconnected", Name: "LocalOnly"},
		{ID: "already-rotated", Name: "UpToDate"},
		{ID: "v2", Name: "Work"},
	}
	f.links.links["already-rotated"] = vaultlink.Link{
		RemoteVaultID: hex.EncodeToString(remote3),
		SealedKey:     sealed3,
		LaterKeys:     []vaultlink.SealedKey{{Epoch: 1, Sealed: sealed3Epoch2}, {Epoch: 2, Sealed: sealed3Epoch2}},
	}
	f.links.links["v2"] = vaultlink.Link{
		RemoteVaultID: hex.EncodeToString(remote2),
		SealedKey:     sealed2,
	}
	f.addSignedEntry(t, remote2, vaultlink.CatalogBody{LocalID: "v2", Name: "Work", Key: f.key0}, true)

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err != nil || rotated != 2 {
		t.Fatalf("got (%d, %v), want (2, nil)", rotated, err)
	}
	if len(f.catalog.appended) != 2 {
		t.Fatalf("appended %d entries, want 2", len(f.catalog.appended))
	}
	if got := f.links.links["v1"].LaterKeys; len(got) != 1 || got[0].Epoch != 2 {
		t.Errorf("v1 later keys = %+v, want epoch 2", got)
	}
	if got := f.links.links["v2"].LaterKeys; len(got) != 1 || got[0].Epoch != 2 {
		t.Errorf("v2 later keys = %+v, want epoch 2", got)
	}
}

func TestExecute_ReturnsPartialCountWhenLaterVaultFails(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	wantErr := errors.New("corrupt link")
	f.host.vaults = []domain.Vault{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}}
	f.links.readErr["v2"] = wantErr

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if !errors.Is(err, wantErr) || rotated != 1 {
		t.Fatalf("got (%d, %v), want (1, %v)", rotated, err, wantErr)
	}
}

func TestExecute_RejectsInvalidRemoteVaultIDHex(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "not-valid-hex!"}

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err == nil || rotated != 0 {
		t.Fatalf("got (%d, %v), want hex decode error", rotated, err)
	}
}

func TestExecute_SkipsVaultWithHigherStoredEpochWithoutServerCalls(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	link := f.links.links["v1"]
	link.LaterKeys = []vaultlink.SealedKey{{Epoch: 3, Sealed: []byte("sealed")}}
	f.links.links["v1"] = link

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err != nil || rotated != 0 {
		t.Fatalf("got (%d, %v), want (0, nil)", rotated, err)
	}
	if f.chain.calls != 0 || f.catalog.getCalls != 0 {
		t.Errorf("chain calls = %d, catalog calls = %d, want 0", f.chain.calls, f.catalog.getCalls)
	}
}

func TestExecute_UsesLastCatalogEntryAndNextCatalogVersion(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 2)
	otherVault := bytes.Repeat([]byte{0x99}, 16)
	key1 := bytes.Repeat([]byte{0x55}, keySize)
	f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{
		LocalID: "v1",
		Name:    "Notes Renamed",
		Key:     f.key0,
		Keys:    []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 1, Key: key1}},
	}, false)
	otherEntry := f.addSignedEntry(t, otherVault, vaultlink.CatalogBody{LocalID: "other", Name: "Other", Key: f.key0}, true)
	expectedPrev := f.format.GetEntryID(otherEntry)

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err != nil || rotated != 1 {
		t.Fatalf("got (%d, %v), want (1, nil)", rotated, err)
	}
	if len(f.catalog.appended) != 1 {
		t.Fatalf("appended = %d, want 1", len(f.catalog.appended))
	}
	appended := f.catalog.appended[0]
	if appended.Version != 4 {
		t.Errorf("version = %d, want 4", appended.Version)
	}
	if !bytes.Equal(appended.PrevHash, expectedPrev[:]) {
		t.Errorf("prevHash = %x, want %x", appended.PrevHash, expectedPrev[:])
	}
	if appended.IsCreatingVault {
		t.Error("IsCreatingVault = true, want false")
	}
	plain, err := f.crypto.OpenData(t.Context(), vaultlink.GetCatalogContext(f.remoteID, appended.Version), appended.EncryptedBody)
	if err != nil {
		t.Fatal(err)
	}
	body, err := vaultlink.ParseCatalogBody(plain)
	if err != nil {
		t.Fatal(err)
	}
	if body.Name != "Notes Renamed" || body.LocalID != "v1" || body.Removed {
		t.Errorf("body = %+v, want preserved name/localID and Removed=false", body)
	}
	if len(body.Keys) != 3 || body.Keys[0].Epoch != 0 || body.Keys[1].Epoch != 1 || body.Keys[2].Epoch != 2 {
		t.Fatalf("keys = %+v, want epochs 0, 1, 2", body.Keys)
	}
	if !bytes.Equal(body.Keys[2].Key, bytes.Repeat([]byte{0x77}, keySize)) {
		t.Errorf("new key = %x, want deterministic random bytes", body.Keys[2].Key)
	}
	keys, err := vaultlink.OpenKeys(t.Context(), f.crypto, f.links.links["v1"])
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 3 || keys[2].Epoch != 2 || !bytes.Equal(keys[2].Key, body.Keys[2].Key) {
		t.Errorf("stored keys = %+v, want 3 keys ending with epoch 2", keys)
	}
}

func TestExecute_HandlesMissingAndRemovedCatalogEntries(t *testing.T) {
	t.Parallel()

	t.Run("vault absent from catalog", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.catalog.entries = nil
		f.addSignedEntry(t, bytes.Repeat([]byte{0x99}, 16), vaultlink.CatalogBody{LocalID: "other", Name: "Other", Key: f.key0}, true)

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 0 || len(f.catalog.appended) != 0 {
			t.Fatalf("got (%d, %v), appended = %d, want (0, nil) and 0 appended", rotated, err, len(f.catalog.appended))
		}
	})

	t.Run("vault marked removed in catalog", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0, Removed: true}, false)

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 0 || len(f.catalog.appended) != 0 || f.links.updates != 0 {
			t.Fatalf("got (%d, %v), appended = %d, updates = %d, want no changes", rotated, err, len(f.catalog.appended), f.links.updates)
		}
	})
}

func TestExecute_AdoptsExistingKeyAtOrAboveAccountEpochWithoutAppending(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 2)
	key2 := bytes.Repeat([]byte{0x66}, keySize)
	f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{
		LocalID: "v1",
		Name:    "Notes",
		Key:     f.key0,
		Keys:    []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 2, Key: key2}},
	}, false)

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err != nil || rotated != 0 || len(f.catalog.appended) != 0 {
		t.Fatalf("got (%d, %v), appended = %d, want (0, nil) and 0 appended", rotated, err, len(f.catalog.appended))
	}
	if f.links.updates != 1 {
		t.Errorf("link updates = %d, want 1", f.links.updates)
	}
	keys, err := vaultlink.OpenKeys(t.Context(), f.crypto, f.links.links["v1"])
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[1].Epoch != 2 || !bytes.Equal(keys[1].Key, key2) {
		t.Errorf("stored keys = %+v, want adopted epoch 2 key", keys)
	}
}

func TestExecute_ReturnsErrOlderKeyWhenCatalogEpochLagsStoredLink(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 3)
	sealed1, err := f.crypto.SealData(t.Context(), vaultlink.GetEpochKeyContext(f.remoteID, 1), bytes.Repeat([]byte{0x33}, keySize))
	if err != nil {
		t.Fatal(err)
	}
	link := f.links.links["v1"]
	link.LaterKeys = []vaultlink.SealedKey{{Epoch: 1, Sealed: sealed1}}
	f.links.links["v1"] = link

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if !errors.Is(err, ErrOlderKey) || rotated != 0 {
		t.Fatalf("got (%d, %v), want (0, ErrOlderKey)", rotated, err)
	}
}

func TestExecute_RetriesAppendConflictUpToMaxTries(t *testing.T) {
	t.Parallel()

	t.Run("succeeds on third try", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.catalog.commitSeq = []bool{false, false, true}

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 1 {
			t.Fatalf("got (%d, %v), want (1, nil)", rotated, err)
		}
		if f.catalog.appendCall != maxTries {
			t.Errorf("append calls = %d, want %d", f.catalog.appendCall, maxTries)
		}
	})

	t.Run("returns ErrCatalogBusy after exhausting retries", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.catalog.commitSeq = []bool{false, false, false}

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if !errors.Is(err, ErrCatalogBusy) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, ErrCatalogBusy)", rotated, err)
		}
		if f.catalog.appendCall != maxTries {
			t.Errorf("append calls = %d, want %d", f.catalog.appendCall, maxTries)
		}
	})

	t.Run("adopts winner key on retry after conflict", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		winnerKey := bytes.Repeat([]byte{0xAA}, keySize)
		f.catalog.appendFn = func(*vaultlink.CatalogEntry) (bool, error) {
			f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{
				LocalID: "v1",
				Name:    "Notes",
				Key:     f.key0,
				Keys:    []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 1, Key: winnerKey}},
			}, false)
			return false, nil
		}

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, nil)", rotated, err)
		}
		if f.catalog.appendCall != 1 {
			t.Errorf("append calls = %d, want 1", f.catalog.appendCall)
		}
		keys, err := vaultlink.OpenKeys(t.Context(), f.crypto, f.links.links["v1"])
		if err != nil {
			t.Fatal(err)
		}
		if len(keys) != 2 || !bytes.Equal(keys[1].Key, winnerKey) {
			t.Errorf("stored keys = %+v, want winner key adopted", keys)
		}
	})
}

func TestExecute_PropagatesDependencyErrors(t *testing.T) {
	t.Parallel()

	t.Run("chain get error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("chain failed")
		f.chain.getErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("invalid stored chain", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.chain.bytes = []byte("not-a-chain")

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if err == nil || rotated != 0 {
			t.Fatalf("got (%d, %v), want chain parse error", rotated, err)
		}
	})

	t.Run("catalog get error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("catalog unavailable")
		f.catalog.getErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("catalog verification error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.format.checkErr = errors.New("bad format")

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, ErrInvalidCatalog) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, ErrInvalidCatalog)", rotated, err)
		}
	})

	t.Run("open body crypto error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("decrypt failed")
		f.crypto.openErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("open body invalid json", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		badBody, err := f.crypto.SealData(t.Context(), vaultlink.GetCatalogContext(f.remoteID, 1), []byte("{invalid"))
		if err != nil {
			t.Fatal(err)
		}
		f.catalog.entries[0].EncryptedBody = badBody
		f.catalog.entries[0].Signature = signFakeBytes(f.identity.identity.DeviceSignKey, f.format.GetEntryMessage(f.catalog.entries[0]))

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if err == nil || rotated != 0 {
			t.Fatalf("got (%d, %v), want json parse error", rotated, err)
		}
	})

	t.Run("random reader error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("entropy exhausted")
		f.random = failingReader{err: wantErr}

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("seal entry body error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("seal body failed")
		f.crypto.sealCalls = 0
		f.crypto.sealFailN = 1
		f.crypto.sealErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("sign entry error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("sign failed")
		f.identity.signErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("append entry error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("append failed")
		f.catalog.appendErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("store keys seal error after commit", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("seal link key failed")
		f.crypto.sealCalls = 0
		f.crypto.sealFailN = 2
		f.crypto.sealErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("store keys update link error before append", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 2)
		f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{
			LocalID: "v1",
			Name:    "Notes",
			Key:     f.key0,
			Keys:    []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 1, Key: bytes.Repeat([]byte{0x44}, keySize)}},
		}, false)
		wantErr := errors.New("write link before append failed")
		f.links.updateErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 || f.catalog.appendCall != 0 {
			t.Fatalf("got (%d, %v), append calls = %d, want (0, %v) and 0 appends", rotated, err, f.catalog.appendCall, wantErr)
		}
	})

	t.Run("store keys update link error after commit", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("write link failed")
		f.links.updateErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})
}

func TestNewEntry_HandlesEmptyCatalogHistory(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	u := NewRotateVaultKeys(f.deps())

	entry, err := u.newEntry(t.Context(), nil, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0}, f.identity.identity)

	if err != nil {
		t.Fatal(err)
	}
	if entry.Version != 1 || entry.PrevHash != nil {
		t.Errorf("entry = version %d prevHash %x, want version 1 and nil prevHash", entry.Version, entry.PrevHash)
	}
}

func TestLoop_BackoffCapsAtLongestWaitAndResetsOnSuccess(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	failErr := errors.New("temporary failure")
	f.chain.getErr = failErr
	h := &fakeHealth{}
	stopErr := errors.New("stop loop")
	clock := &fakeClock{
		now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		onNth: func(call int, _ time.Duration) error {
			switch call {
			case 7:
				f.chain.getErr = nil
			case 9:
				return stopErr
			}
			return nil
		},
	}

	loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h, IsIdle: nil}, clock)
	err := loop.Execute(t.Context())

	if !errors.Is(err, stopErr) {
		t.Fatalf("err = %v, want %v", err, stopErr)
	}
	wantWaits := []time.Duration{
		10 * time.Second,
		20 * time.Second,
		40 * time.Second,
		80 * time.Second,
		160 * time.Second,
		5 * time.Minute,
		5 * time.Minute,
		10 * time.Second,
		10 * time.Second,
	}
	if len(clock.waits) != len(wantWaits) {
		t.Fatalf("waits = %v, want %v", clock.waits, wantWaits)
	}
	for i := range wantWaits {
		if clock.waits[i] != wantWaits[i] {
			t.Errorf("wait[%d] = %v, want %v", i, clock.waits[i], wantWaits[i])
		}
	}
	if len(h.reported) != 7 {
		t.Errorf("reported count = %d, want 7", len(h.reported))
	}
	if len(h.cleared) != 1 || h.cleared[0] != failedKey {
		t.Errorf("cleared = %v, want [%s] once", h.cleared, failedKey)
	}
}

func TestLoop_IdleRespectsMinimumMinuteAndLargerBackoff(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	f.chain.getErr = errors.New("still failing")
	h := &fakeHealth{}
	stopErr := errors.New("stop")
	clock := &fakeClock{
		now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		onNth: func(call int, _ time.Duration) error {
			if call == 5 {
				return stopErr
			}
			return nil
		},
	}

	loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h, IsIdle: func() bool { return true }}, clock)
	err := loop.Execute(t.Context())

	if !errors.Is(err, stopErr) || !errors.Is(err, f.chain.getErr) {
		t.Fatalf("err = %v, want joined stop and failure errors", err)
	}
	wantWaits := []time.Duration{
		time.Minute,
		time.Minute,
		time.Minute,
		80 * time.Second,
		160 * time.Second,
	}
	if len(clock.waits) != len(wantWaits) {
		t.Fatalf("waits = %v, want %v", clock.waits, wantWaits)
	}
	for i := range wantWaits {
		if clock.waits[i] != wantWaits[i] {
			t.Errorf("wait[%d] = %v, want %v", i, clock.waits[i], wantWaits[i])
		}
	}

	activeClock := &fakeClock{
		now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		onNth: func(int, time.Duration) error {
			return stopErr
		},
	}
	f.chain.getErr = nil
	activeLoop := NewLoop(LoopDeps{Deps: f.deps(), Health: &fakeHealth{}, IsIdle: func() bool { return false }}, activeClock)
	if activeErr := activeLoop.Execute(t.Context()); !errors.Is(activeErr, stopErr) {
		t.Fatalf("active loop err = %v, want %v", activeErr, stopErr)
	}
	if len(activeClock.waits) != 1 || activeClock.waits[0] != roundInterval {
		t.Errorf("active waits = %v, want [%v]", activeClock.waits, roundInterval)
	}
}

func TestLoop_ReportHandlesIgnoredErrorsTruncationAndHealthFailures(t *testing.T) {
	t.Parallel()

	t.Run("ignores ErrNoIdentity ErrUnreachable and canceled context", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{}
		loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h}, &fakeClock{})

		loop.report(t.Context(), session.ErrNoIdentity)
		loop.report(t.Context(), session.ErrUnreachable)

		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		loop.report(canceled, errors.New("after cancel"))

		if len(h.reported) != 0 {
			t.Errorf("reported = %+v, want none", h.reported)
		}
	})

	t.Run("truncates detail longer than maxDetail runes", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{}
		loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h}, &fakeClock{})
		longText := strings.Repeat("ж", maxDetail+15)

		loop.report(t.Context(), errors.New(longText))

		if len(h.reported) != 1 {
			t.Fatalf("reported = %d, want 1", len(h.reported))
		}
		item := h.reported[0]
		if item.Key != failedKey || item.Severity != health.Warning || item.Text != failedText {
			t.Errorf("item = %+v, want key=%s severity=Warning text=%s", item, failedKey, failedText)
		}
		if got := len([]rune(item.Detail)); got != maxDetail {
			t.Errorf("detail rune count = %d, want %d", got, maxDetail)
		}
	})

	t.Run("retries clear until health accepts it", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{clearErr: errors.New("host busy")}
		loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h}, &fakeClock{})

		loop.report(t.Context(), nil)
		if loop.isClean {
			t.Fatal("isClean = true after failed clear, want false")
		}
		h.clearErr = nil
		loop.report(t.Context(), nil)
		loop.report(t.Context(), nil)

		if len(h.cleared) != 1 {
			t.Errorf("cleared = %d, want 1 after initial clear succeeds", len(h.cleared))
		}
	})

	t.Run("keeps isFailed false when report fails", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{reportErr: errors.New("host busy")}
		loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h}, &fakeClock{})

		loop.report(t.Context(), errors.New("rotation error"))

		if loop.isFailed {
			t.Error("isFailed = true after failed report, want false")
		}
	})
}
