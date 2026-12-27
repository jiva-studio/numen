package cloud

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

type stubCatalogEntries struct {
	getEntries []*syncv1.CatalogEntry
	getErr     error
	getSince   uint64
	getCalls   int

	appendResp  *syncv1.AppendCatalogEntryResponse
	appendErr   error
	appended    *syncv1.CatalogEntry
	appendCalls int
}

func (s *stubCatalogEntries) GetCatalog(_ context.Context, sinceVersion uint64) ([]*syncv1.CatalogEntry, error) {
	s.getCalls++
	s.getSince = sinceVersion
	return s.getEntries, s.getErr
}

func (s *stubCatalogEntries) AppendCatalogEntry(_ context.Context, entry *syncv1.CatalogEntry) (*syncv1.AppendCatalogEntryResponse, error) {
	s.appendCalls++
	s.appended = entry
	return s.appendResp, s.appendErr
}

type stubCatalogVaults struct {
	usage    []*syncv1.VaultUsage
	usageErr error

	deleteResp  *syncv1.DeleteVaultResponse
	deleteErr   error
	deletedID   []byte
	deletedChID []byte
	deletedSig  []byte
}

func (s *stubCatalogVaults) GetVaultUsage(context.Context) ([]*syncv1.VaultUsage, error) {
	return s.usage, s.usageErr
}

func (s *stubCatalogVaults) DeleteVault(_ context.Context, vaultID, challengeID, signature []byte) (*syncv1.DeleteVaultResponse, error) {
	s.deletedID = append([]byte(nil), vaultID...)
	s.deletedChID = append([]byte(nil), challengeID...)
	s.deletedSig = append([]byte(nil), signature...)
	return s.deleteResp, s.deleteErr
}

func TestCatalog_GetEntries(t *testing.T) {
	t.Parallel()
	wireEntry := &syncv1.CatalogEntry{
		Version:             1,
		VaultId:             bytes.Repeat([]byte{0x11}, 16),
		CreatesVault:        true,
		AuthorDeviceSignKey: bytes.Repeat([]byte{0x12}, 32),
		Signature:           bytes.Repeat([]byte{0x13}, 64),
		EncBody:             []byte("enc-body"),
	}
	unknownField := []byte{0xa0, 0x06, 0x2a}
	wireEntry.ProtoReflect().SetUnknown(unknownField)
	entries := &stubCatalogEntries{getEntries: []*syncv1.CatalogEntry{nil, wireEntry}}
	cat := NewCatalog(entries, &stubCatalogVaults{})

	got, err := cat.GetEntries(t.Context())
	if err != nil {
		t.Fatalf("GetEntries() error = %v", err)
	}
	if entries.getCalls != 1 || entries.getSince != 0 {
		t.Errorf("GetCatalog calls=%d since=%d, want 1, 0", entries.getCalls, entries.getSince)
	}
	if len(got) != 2 || got[0] != nil {
		t.Fatalf("GetEntries() = %+v, want [nil, entry]", got)
	}
	item := got[1]
	if item.Version != 1 || !bytes.Equal(item.VaultID, wireEntry.GetVaultId()) || !item.IsCreatingVault ||
		!bytes.Equal(item.AuthorKey, wireEntry.GetAuthorDeviceSignKey()) || !bytes.Equal(item.Signature, wireEntry.GetSignature()) ||
		!bytes.Equal(item.EncryptedBody, wireEntry.GetEncBody()) || len(item.StoredBytes) == 0 {
		t.Errorf("converted entry = %+v", item)
	}
	wantStored, err := syncprotocol.EncodeCatalogEntry(wireEntry)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(item.StoredBytes, wantStored) || !bytes.Contains(item.StoredBytes, unknownField) {
		t.Errorf("StoredBytes = %x, want %x with the unknown field %x", item.StoredBytes, wantStored, unknownField)
	}

	readErr := errors.New("catalog unavailable")
	entries.getErr = readErr
	if _, err := cat.GetEntries(t.Context()); !errors.Is(err, readErr) {
		t.Errorf("GetEntries(error) = %v, want %v", err, readErr)
	}
}

func TestCatalog_AppendEntry(t *testing.T) {
	t.Parallel()
	entries := &stubCatalogEntries{appendResp: &syncv1.AppendCatalogEntryResponse{Committed: true}}
	cat := NewCatalog(entries, &stubCatalogVaults{})

	entry := &vaultlink.CatalogEntry{
		Version:         2,
		PrevHash:        bytes.Repeat([]byte{0x21}, 32),
		VaultID:         bytes.Repeat([]byte{0x22}, 16),
		IsCreatingVault: false,
		AuthorKey:       bytes.Repeat([]byte{0x23}, 32),
		Signature:       bytes.Repeat([]byte{0x24}, 64),
		EncryptedBody:   []byte("body-v2"),
	}
	committed, err := cat.AppendEntry(t.Context(), entry)
	if err != nil || !committed {
		t.Fatalf("AppendEntry() = %v, %v, want true, nil", committed, err)
	}
	got := entries.appended
	if got == nil || got.GetVersion() != 2 || !bytes.Equal(got.GetPrevHash(), entry.PrevHash) ||
		!bytes.Equal(got.GetVaultId(), entry.VaultID) || got.GetCreatesVault() ||
		!bytes.Equal(got.GetAuthorDeviceSignKey(), entry.AuthorKey) || !bytes.Equal(got.GetSignature(), entry.Signature) ||
		!bytes.Equal(got.GetEncBody(), entry.EncryptedBody) {
		t.Errorf("wire entry mismatch: %+v", got)
	}

	entries.appendResp = &syncv1.AppendCatalogEntryResponse{Committed: false}
	committed, err = cat.AppendEntry(t.Context(), nil)
	if err != nil || committed || entries.appended != nil {
		t.Errorf("AppendEntry(nil) = %v, %v, appended=%v, want false, nil, nil", committed, err, entries.appended)
	}

	appendErr := errors.New("append failed")
	entries.appendResp = nil
	entries.appendErr = appendErr
	committed, err = cat.AppendEntry(t.Context(), entry)
	if committed || !errors.Is(err, appendErr) {
		t.Errorf("AppendEntry(error) = %v, %v, want false, %v", committed, err, appendErr)
	}
}

func TestCatalog_GetUsageAndDelete(t *testing.T) {
	t.Parallel()
	vaultA := bytes.Repeat([]byte{0x31}, 16)
	vaultB := bytes.Repeat([]byte{0x32}, 16)
	vaults := &stubCatalogVaults{
		usage: []*syncv1.VaultUsage{
			{VaultId: vaultA, UsedBytes: 1024},
			{VaultId: vaultB, UsedBytes: 4096},
		},
	}
	cat := NewCatalog(&stubCatalogEntries{}, vaults)

	got, err := cat.GetUsage(t.Context())
	if err != nil {
		t.Fatalf("GetUsage() error = %v", err)
	}
	if len(got) != 2 || !bytes.Equal(got[0].VaultID, vaultA) || got[0].UsedBytes != 1024 ||
		!bytes.Equal(got[1].VaultID, vaultB) || got[1].UsedBytes != 4096 {
		t.Errorf("GetUsage() = %+v", got)
	}

	usageErr := errors.New("usage failed")
	vaults.usageErr = usageErr
	if _, err := cat.GetUsage(t.Context()); !errors.Is(err, usageErr) {
		t.Errorf("GetUsage(error) = %v, want %v", err, usageErr)
	}

	chID := bytes.Repeat([]byte{0x33}, 16)
	sig := bytes.Repeat([]byte{0x34}, 64)
	if err := cat.Delete(t.Context(), vaultA, chID, sig); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if !bytes.Equal(vaults.deletedID, vaultA) || !bytes.Equal(vaults.deletedChID, chID) || !bytes.Equal(vaults.deletedSig, sig) {
		t.Errorf("DeleteVault args = (%x, %x, %x)", vaults.deletedID, vaults.deletedChID, vaults.deletedSig)
	}

	delErr := errors.New("delete failed")
	vaults.deleteErr = delErr
	if err := cat.Delete(t.Context(), vaultA, chID, sig); !errors.Is(err, delErr) {
		t.Errorf("Delete(error) = %v, want %v", err, delErr)
	}
}

func TestCatalog_ReplayEntry(t *testing.T) {
	t.Parallel()
	entries := &stubCatalogEntries{appendResp: &syncv1.AppendCatalogEntryResponse{Committed: true}}
	cat := NewCatalog(entries, &stubCatalogVaults{})

	committed, version, err := cat.ReplayEntry(t.Context(), []byte{0xff, 0xff, 0xff})
	if err == nil || committed || version != 0 || entries.appendCalls != 0 {
		t.Errorf("ReplayEntry(invalid) = (%v, %d, %v), calls=%d", committed, version, err, entries.appendCalls)
	}

	wireEntry := &syncv1.CatalogEntry{
		Version:             4,
		PrevHash:            bytes.Repeat([]byte{0x41}, 32),
		VaultId:             bytes.Repeat([]byte{0x42}, 16),
		AuthorDeviceSignKey: bytes.Repeat([]byte{0x43}, 32),
		Signature:           bytes.Repeat([]byte{0x44}, 64),
		EncBody:             []byte("replayed"),
	}
	stored, err := syncprotocol.EncodeCatalogEntry(wireEntry)
	if err != nil {
		t.Fatal(err)
	}

	committed, version, err = cat.ReplayEntry(t.Context(), stored)
	if err != nil || !committed || version != 4 || entries.appendCalls != 1 {
		t.Fatalf("ReplayEntry(valid) = (%v, %d, %v), calls=%d", committed, version, err, entries.appendCalls)
	}

	replayErr := errors.New("server busy")
	entries.appendResp = nil
	entries.appendErr = replayErr
	committed, version, err = cat.ReplayEntry(t.Context(), stored)
	if !errors.Is(err, replayErr) || committed || version != 4 {
		t.Errorf("ReplayEntry(append error) = (%v, %d, %v), want false, 4, %v", committed, version, err, replayErr)
	}
}

func TestCatalogFormat_Methods(t *testing.T) {
	t.Parallel()
	var format CatalogFormat

	if err := format.CheckEntry(nil); !errors.Is(err, syncprotocol.ErrInvalidCatalogEntry) {
		t.Errorf("CheckEntry(nil) = %v, want ErrInvalidCatalogEntry", err)
	}

	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	entry := &vaultlink.CatalogEntry{
		Version:         1,
		VaultID:         bytes.Repeat([]byte{0x51}, 16),
		IsCreatingVault: true,
		AuthorKey:       device.Public().Sign,
		Signature:       bytes.Repeat([]byte{0x52}, 64),
		EncryptedBody:   []byte("sealed-catalog-body"),
	}
	if err := format.CheckEntry(entry); err != nil {
		t.Fatalf("CheckEntry(valid) error = %v", err)
	}

	msg := format.GetEntryMessage(entry)
	if len(msg) == 0 || !bytes.Equal(msg, syncprotocol.GetCatalogEntryMessage(convertWireEntry(entry))) {
		t.Errorf("GetEntryMessage mismatch")
	}

	sig := device.SignForPlugin(accountprotocol.SignInPluginID, msg)
	entry.Signature = sig[:]
	if !format.VerifySignature(device.Public().Sign, entry.Signature, msg) {
		t.Error("VerifySignature(valid) = false, want true")
	}
	if format.VerifySignature(device.Public().Sign, entry.Signature, []byte("wrong-message")) {
		t.Error("VerifySignature(wrong message) = true, want false")
	}
	if format.VerifySignature(device.Public().Sign, []byte("short"), msg) {
		t.Error("VerifySignature(short) = true, want false")
	}

	entryID := format.GetEntryID(entry)
	if entryID != syncprotocol.GetCatalogEntryID(convertWireEntry(entry)) || entryID == ([32]byte{}) {
		t.Errorf("GetEntryID = %x", entryID)
	}

	// EncodeEntry without StoredBytes encodes canonically.
	encoded, err := format.EncodeEntry(entry)
	if err != nil || len(encoded) == 0 {
		t.Fatalf("EncodeEntry(without StoredBytes) = %x, %v", encoded, err)
	}

	// DecodeEntry round-trips fields and preserves StoredBytes.
	decoded, err := NewCatalog(nil, nil).DecodeEntry(encoded)
	if err != nil {
		t.Fatalf("DecodeEntry() error = %v", err)
	}
	if decoded.Version != 1 || !bytes.Equal(decoded.VaultID, entry.VaultID) || !decoded.IsCreatingVault ||
		!bytes.Equal(decoded.AuthorKey, entry.AuthorKey) || !bytes.Equal(decoded.Signature, entry.Signature) ||
		!bytes.Equal(decoded.EncryptedBody, entry.EncryptedBody) || !bytes.Equal(decoded.StoredBytes, encoded) {
		t.Errorf("DecodeEntry() = %+v", decoded)
	}

	// DecodeEntry rejects invalid bytes.
	if _, err := NewCatalog(nil, nil).DecodeEntry([]byte{0xff, 0xff}); !errors.Is(err, syncprotocol.ErrInvalidCatalogEntry) {
		t.Errorf("DecodeEntry(invalid) = %v, want ErrInvalidCatalogEntry", err)
	}

	// EncodeEntry with StoredBytes returns StoredBytes directly.
	customBytes := []byte("preserved-bytes")
	withStored := *entry
	withStored.StoredBytes = customBytes
	gotStored, err := format.EncodeEntry(&withStored)
	if err != nil || !bytes.Equal(gotStored, customBytes) {
		t.Errorf("EncodeEntry(with StoredBytes) = %q, %v, want %q, nil", gotStored, err, customBytes)
	}

	// EncodeEntry(nil) does not panic.
	if gotNil, err := format.EncodeEntry(nil); err != nil || len(gotNil) != 0 {
		t.Errorf("EncodeEntry(nil) = %x, %v, want empty, nil", gotNil, err)
	}
}
