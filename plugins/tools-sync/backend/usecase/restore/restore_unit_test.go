package restore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	domainrestore "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

type fakeAccountChain struct {
	raw       []byte
	getErr    error
	sendErr   error
	sendCalls int
}

func (c *fakeAccountChain) GetAccountChain(context.Context) ([]byte, error) {
	if c.getErr != nil {
		return nil, c.getErr
	}
	return c.raw, nil
}

func (c *fakeAccountChain) SendAccountChain(context.Context) error {
	c.sendCalls++
	return c.sendErr
}

func (*fakeAccountChain) AppendChain(_ context.Context, chain []byte) ([]byte, error) {
	return chain, nil
}

type fakeAccountMirror struct {
	journal     domainrestore.Journal
	readErr     error
	writeErr    error
	writeCalls  int
	lastJournal domainrestore.Journal
}

func (*fakeAccountMirror) ReadPin(context.Context, string) ([]byte, error) { return nil, nil }
func (*fakeAccountMirror) WritePin(context.Context, string, []byte) error  { return nil }

func (m *fakeAccountMirror) ReadJournal(_ context.Context, _ domainrestore.Kind) (domainrestore.Journal, error) {
	if m.readErr != nil {
		return domainrestore.Journal{}, m.readErr
	}
	return m.journal, nil
}

func (m *fakeAccountMirror) WriteJournal(_ context.Context, journal domainrestore.Journal) error {
	m.writeCalls++
	m.lastJournal = journal
	if m.writeErr != nil {
		return m.writeErr
	}
	m.journal = journal
	return nil
}

type fakeAccountCatalog struct {
	entries  []*vaultlink.CatalogEntry
	getCalls int
	getFn    func(call int) ([]*vaultlink.CatalogEntry, error)
	replayFn func(call int, stored []byte) (bool, uint64, error)
	replayed [][]byte
	format   *fakeJournalFormat
}

func (c *fakeAccountCatalog) DecodeEntry(stored []byte) (*vaultlink.CatalogEntry, error) {
	return c.format.DecodeEntry(stored)
}

func (c *fakeAccountCatalog) GetEntries(context.Context) ([]*vaultlink.CatalogEntry, error) {
	c.getCalls++
	if c.getFn != nil {
		return c.getFn(c.getCalls)
	}
	return append([]*vaultlink.CatalogEntry(nil), c.entries...), nil
}

func (c *fakeAccountCatalog) ReplayEntry(_ context.Context, stored []byte) (bool, uint64, error) {
	c.replayed = append(c.replayed, append([]byte(nil), stored...))
	if c.replayFn != nil {
		return c.replayFn(len(c.replayed), stored)
	}
	return true, uint64(len(c.replayed)), nil
}

type fakeJournalFormat struct {
	encodeErr error
	decodeErr error
}

type encodedCatalogEntry struct {
	Version         uint64 `json:"version"`
	PrevHash        []byte `json:"prevHash,omitempty"`
	VaultID         []byte `json:"vaultId,omitempty"`
	IsCreatingVault bool   `json:"isCreatingVault,omitempty"`
	AuthorKey       []byte `json:"authorKey,omitempty"`
	Signature       []byte `json:"signature,omitempty"`
	EncryptedBody   []byte `json:"encryptedBody,omitempty"`
	StoredBytes     []byte `json:"storedBytes,omitempty"`
}

func (f *fakeJournalFormat) EncodeEntry(entry *vaultlink.CatalogEntry) ([]byte, error) {
	if f.encodeErr != nil {
		return nil, f.encodeErr
	}
	raw, err := json.Marshal(encodedCatalogEntry{
		Version:         entry.Version,
		PrevHash:        entry.PrevHash,
		VaultID:         entry.VaultID,
		IsCreatingVault: entry.IsCreatingVault,
		AuthorKey:       entry.AuthorKey,
		Signature:       entry.Signature,
		EncryptedBody:   entry.EncryptedBody,
		StoredBytes:     entry.StoredBytes,
	})
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func (f *fakeJournalFormat) DecodeEntry(stored []byte) (*vaultlink.CatalogEntry, error) {
	if f.decodeErr != nil {
		return nil, f.decodeErr
	}
	var wire encodedCatalogEntry
	if err := json.Unmarshal(stored, &wire); err != nil {
		return nil, err
	}
	return &vaultlink.CatalogEntry{
		Version:         wire.Version,
		PrevHash:        wire.PrevHash,
		VaultID:         wire.VaultID,
		IsCreatingVault: wire.IsCreatingVault,
		AuthorKey:       wire.AuthorKey,
		Signature:       wire.Signature,
		EncryptedBody:   wire.EncryptedBody,
		StoredBytes:     wire.StoredBytes,
	}, nil
}

func (*fakeJournalFormat) CheckEntry(*vaultlink.CatalogEntry) error { return nil }

func (*fakeJournalFormat) GetEntryID(entry *vaultlink.CatalogEntry) [32]byte {
	return sha256.Sum256(fmt.Appendf(nil, "entry:%x:%x", getTestEntryMessage(entry), entry.Signature))
}

func (*fakeJournalFormat) GetEntryMessage(entry *vaultlink.CatalogEntry) []byte {
	return getTestEntryMessage(entry)
}

func (*fakeJournalFormat) VerifySignature(key, signature, message []byte) bool {
	return bytes.Equal(signature, signTestRevision(key, message))
}

func getTestEntryMessage(entry *vaultlink.CatalogEntry) []byte {
	return fmt.Appendf(nil, "message:%d:%x:%x:%t:%x:%x", entry.Version, entry.PrevHash, entry.VaultID, entry.IsCreatingVault, entry.AuthorKey, entry.EncryptedBody)
}

type recoverFixture struct {
	epochs    *fakeEpochs
	mirror    *fakeAccountMirror
	catalog   *fakeAccountCatalog
	format    *fakeJournalFormat
	chain     *fakeAccountChain
	deviceKey []byte
	uc        *RecoverAccount
}

func newRecoverFixture(t *testing.T) *recoverFixture {
	t.Helper()
	chainBytes, deviceKey := newTestRestoreChain(t)
	format := &fakeJournalFormat{}
	f := &recoverFixture{
		epochs:    &fakeEpochs{id: []byte("epoch-0001")},
		mirror:    &fakeAccountMirror{},
		format:    format,
		catalog:   &fakeAccountCatalog{format: format},
		chain:     &fakeAccountChain{raw: chainBytes},
		deviceKey: deviceKey,
	}
	f.uc = NewRecoverAccount(AccountDeps{
		Epochs:        f.epochs,
		Mirror:        f.mirror,
		Catalog:       f.catalog,
		CatalogFormat: f.format,
		Chain:         f.chain,
		Identity:      &fakeIdentity{id: session.Identity{DeviceSignKey: deviceKey, Chain: chainBytes}},
	})
	return f
}

func newTestCatalogEntry(f *fakeJournalFormat, version uint64, authorKey []byte) *vaultlink.CatalogEntry {
	entry := &vaultlink.CatalogEntry{
		Version:   version,
		VaultID:   makeTestID(byte(version & 0xff)),
		AuthorKey: authorKey,
	}
	if version > 1 {
		previous := f.GetEntryID(newTestCatalogEntry(f, version-1, authorKey))
		entry.PrevHash = previous[:]
	}
	entry.Signature = signTestRevision(authorKey, f.GetEntryMessage(entry))
	return entry
}

func encodeTestCatalogEntry(t *testing.T, f *fakeJournalFormat, version uint64, authorKey []byte) (*vaultlink.CatalogEntry, []byte) {
	t.Helper()
	entry := newTestCatalogEntry(f, version, authorKey)
	raw, err := f.EncodeEntry(entry)
	if err != nil {
		t.Fatal(err)
	}
	return entry, raw
}

func TestRecoverAccount_EpochsErrorStopsEarly(t *testing.T) {
	f := newRecoverFixture(t)
	wantErr := errors.New("epochs failed")
	f.epochs.err = wantErr

	err := f.uc.Execute(t.Context())
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
	if f.chain.sendCalls != 0 || f.catalog.getCalls != 0 {
		t.Errorf("unexpected downstream calls: send=%d get=%d", f.chain.sendCalls, f.catalog.getCalls)
	}
}

func TestRecoverAccount_NilEpochRequiresEmptyCatalog(t *testing.T) {
	t.Run("non-empty catalog returns ErrEpochUntrusted", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.epochs.id = nil
		e1, _ := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		f.catalog.entries = []*vaultlink.CatalogEntry{e1}

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, ErrEpochUntrusted) || !strings.Contains(err.Error(), "the server announced no restore") {
			t.Fatalf("err = %v, want ErrEpochUntrusted", err)
		}
		if f.chain.sendCalls != 0 {
			t.Errorf("sendCalls = %d, want 0", f.chain.sendCalls)
		}
	})

	t.Run("catalog get entries error", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.epochs.id = nil
		wantErr := errors.New("catalog list failed")
		f.catalog.getFn = func(int) ([]*vaultlink.CatalogEntry, error) { return nil, wantErr }

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if f.chain.sendCalls != 0 {
			t.Errorf("sendCalls = %d, want 0", f.chain.sendCalls)
		}
	})

	t.Run("empty catalog proceeds to send chain and replay", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.epochs.id = nil
		_, raw1 := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1}}

		if err := f.uc.Execute(t.Context()); err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		if f.chain.sendCalls != 1 {
			t.Errorf("sendCalls = %d, want 1", f.chain.sendCalls)
		}
		if len(f.catalog.replayed) != 1 || !bytes.Equal(f.catalog.replayed[0], raw1) {
			t.Errorf("replayed = %d entries, want [raw1]", len(f.catalog.replayed))
		}
	})
}

func TestRecoverAccount_SendAccountChainError(t *testing.T) {
	f := newRecoverFixture(t)
	wantErr := errors.New("send chain failed")
	f.chain.sendErr = wantErr

	err := f.uc.Execute(t.Context())
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}

func TestRecoverAccount_JournalReadAndEmptyCache(t *testing.T) {
	t.Run("read journal error", func(t *testing.T) {
		f := newRecoverFixture(t)
		wantErr := errors.New("mirror read failed")
		f.mirror.readErr = wantErr

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("empty journal skips replay", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: nil}

		if err := f.uc.Execute(t.Context()); err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		if f.chain.sendCalls != 1 || len(f.catalog.replayed) != 0 {
			t.Errorf("sendCalls=%d replayed=%d", f.chain.sendCalls, len(f.catalog.replayed))
		}
	})
}

func TestRecoverAccount_CheckAuthorsAndDropForeign(t *testing.T) {
	t.Run("get account chain error does not drop journal", func(t *testing.T) {
		f := newRecoverFixture(t)
		_, raw1 := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1}}
		wantErr := errors.New("chain read failed")
		f.chain.getErr = wantErr

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if f.mirror.writeCalls != 0 {
			t.Errorf("writeCalls = %d, want 0", f.mirror.writeCalls)
		}
	})

	t.Run("corrupt account chain does not drop journal", func(t *testing.T) {
		f := newRecoverFixture(t)
		_, raw1 := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1}}
		f.chain.raw = []byte("corrupt-chain")

		err := f.uc.Execute(t.Context())
		if err == nil || !strings.Contains(err.Error(), "read the chain of the server") {
			t.Fatalf("err = %v, want chain parse error", err)
		}
		if f.mirror.writeCalls != 0 {
			t.Errorf("writeCalls = %d, want 0", f.mirror.writeCalls)
		}
	})

	t.Run("decode entry error does not drop journal", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{[]byte("raw")}}
		wantErr := errors.New("decode failed")
		f.format.decodeErr = wantErr

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if f.mirror.writeCalls != 0 {
			t.Errorf("writeCalls = %d, want 0", f.mirror.writeCalls)
		}
	})

	t.Run("foreign author drops journal and returns ErrForeignJournal", func(t *testing.T) {
		f := newRecoverFixture(t)
		_, otherDevice := newTestRestoreChain(t)
		_, raw1 := encodeTestCatalogEntry(t, f.format, 1, otherDevice)
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1}}

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, ErrForeignJournal) {
			t.Fatalf("err = %v, want ErrForeignJournal", err)
		}
		if f.mirror.writeCalls != 1 || f.mirror.lastJournal.Kind != domainrestore.KindCatalog || len(f.mirror.lastJournal.Entries) != 0 {
			t.Errorf("mirror drop mismatch: calls=%d journal=%+v", f.mirror.writeCalls, f.mirror.lastJournal)
		}
		if len(f.catalog.replayed) != 0 {
			t.Errorf("replayed = %d, want 0", len(f.catalog.replayed))
		}
	})

	t.Run("foreign author write journal error is returned", func(t *testing.T) {
		f := newRecoverFixture(t)
		_, otherDevice := newTestRestoreChain(t)
		_, raw1 := encodeTestCatalogEntry(t, f.format, 1, otherDevice)
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1}}
		wantErr := errors.New("mirror write failed")
		f.mirror.writeErr = wantErr

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}

func TestRecoverAccount_ReplayPaths(t *testing.T) {
	t.Run("replays missing suffix in order", func(t *testing.T) {
		f := newRecoverFixture(t)
		e1, raw1 := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		_, raw2 := encodeTestCatalogEntry(t, f.format, 2, f.deviceKey)
		_, raw3 := encodeTestCatalogEntry(t, f.format, 3, f.deviceKey)
		f.catalog.entries = []*vaultlink.CatalogEntry{e1}
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1, raw2, raw3}}

		if err := f.uc.Execute(t.Context()); err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		if len(f.catalog.replayed) != 2 || !bytes.Equal(f.catalog.replayed[0], raw2) || !bytes.Equal(f.catalog.replayed[1], raw3) {
			t.Fatalf("replayed mismatch: got %d entries", len(f.catalog.replayed))
		}
	})

	t.Run("server equal to cache replays nothing", func(t *testing.T) {
		f := newRecoverFixture(t)
		e1, raw1 := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		f.catalog.entries = []*vaultlink.CatalogEntry{e1}
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1}}

		if err := f.uc.Execute(t.Context()); err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		if len(f.catalog.replayed) != 0 {
			t.Errorf("replayed = %d, want 0", len(f.catalog.replayed))
		}
	})

	t.Run("diverged server log returns ErrDiverged", func(t *testing.T) {
		f := newRecoverFixture(t)
		eServer := &vaultlink.CatalogEntry{Version: 1, VaultID: makeTestID(0x91), AuthorKey: f.deviceKey}
		_, rawCache := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		f.catalog.entries = []*vaultlink.CatalogEntry{eServer}
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{rawCache}}

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, ErrDiverged) {
			t.Fatalf("err = %v, want ErrDiverged", err)
		}
		if len(f.catalog.replayed) != 0 {
			t.Errorf("replayed = %d, want 0", len(f.catalog.replayed))
		}
	})

	t.Run("catalog get entries error during replay", func(t *testing.T) {
		f := newRecoverFixture(t)
		_, raw1 := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1}}
		wantErr := errors.New("replay get failed")
		f.catalog.getFn = func(int) ([]*vaultlink.CatalogEntry, error) { return nil, wantErr }

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("encode server entry error", func(t *testing.T) {
		f := newRecoverFixture(t)
		e1, raw1 := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		f.catalog.entries = []*vaultlink.CatalogEntry{e1}
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1}}
		wantErr := errors.New("encode failed")
		f.format.encodeErr = wantErr

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("replay entry error", func(t *testing.T) {
		f := newRecoverFixture(t)
		_, raw1 := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1}}
		wantErr := errors.New("replay rpc failed")
		f.catalog.replayFn = func(int, []byte) (bool, uint64, error) { return false, 0, wantErr }

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("replay entry not committed returns ErrDiverged with version", func(t *testing.T) {
		f := newRecoverFixture(t)
		_, raw1 := encodeTestCatalogEntry(t, f.format, 1, f.deviceKey)
		f.mirror.journal = domainrestore.Journal{Kind: domainrestore.KindCatalog, Entries: [][]byte{raw1}}
		f.catalog.replayFn = func(int, []byte) (bool, uint64, error) { return false, 7, nil }

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, ErrDiverged) || !strings.Contains(err.Error(), "entry 7") {
			t.Fatalf("err = %v, want ErrDiverged mentioning entry 7", err)
		}
	})
}
