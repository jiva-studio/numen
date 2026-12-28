package sharelog

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
)

const testVault domain.VaultID = "vault-log"

var errFake = errors.New("fake failure")

// fakeReader serves one share, at the folder Docs.
type fakeReader struct{ root domainshare.Root }

func (f *fakeReader) GetRoot(_ context.Context, _ domain.VaultID, folder string, missing error) (domainshare.Root, error) {
	if folder != f.root.Folder {
		return domainshare.Root{}, missing
	}
	return f.root, nil
}

type fakeLinks struct {
	ports.Links
	err   error
	reads int
}

func (f *fakeLinks) ReadLink(context.Context, domain.VaultID) (vaultlink.Link, error) {
	f.reads++
	return vaultlink.Link{CatalogName: "My Vault"}, f.err
}

// fakeShares records the entries appended and commits them, or answers with commit.
type fakeShares struct {
	ports.ShareOwner
	commit   func(call int) (bool, error)
	appended []*domainshare.LogEntry
}

func (f *fakeShares) AppendLogEntry(_ context.Context, entry *domainshare.LogEntry, _ []*domainshare.MemberSeal, _ uint64) (bool, error) {
	f.appended = append(f.appended, entry)
	if f.commit != nil {
		return f.commit(len(f.appended))
	}
	return true, nil
}

type fakeClock struct{ ports.Clock }

func (fakeClock) Now() time.Time { return time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC) }

type writerHarness struct {
	shareID  []byte
	key      [32]byte
	links    *fakeLinks
	shares   *fakeShares
	crypto   *receivetest.Crypto
	identity *receivetest.Identity
	deps     Deps
}

func newWriterHarness() *writerHarness {
	h := &writerHarness{
		shareID: bytes.Repeat([]byte{3}, 16), key: [32]byte{0x99}, links: &fakeLinks{}, shares: &fakeShares{}, crypto: &receivetest.Crypto{},
		identity: &receivetest.Identity{Pub: session.Identity{DeviceSignKey: bytes.Repeat([]byte{4}, 32)}},
	}
	root := domainshare.Root{ID: h.shareID, Folder: "Docs", Keys: domainshare.Keys{}.Add(0, h.key), Version: 1, HeadID: [32]byte{0xcd}}
	h.deps = Deps{
		Reader: &fakeReader{root: root}, Shares: h.shares, Format: &receivetest.LogFormat{}, Crypto: h.crypto, Entries: syncformat.New(),
		Identity: h.identity, Links: h.links, Clock: fakeClock{}, Random: rand.Reader,
	}
	return h
}

func (h *writerHarness) signAt(t *testing.T, version uint64, draft domainshare.LogDraft) (*domainshare.LogEntry, error) {
	t.Helper()
	draft.Key, draft.Body.Folder = h.key, draft.Folder
	return NewWriter(h.deps).Sign(t.Context(), testVault, h.shareID, version, [32]byte{0xab}, draft)
}

func (h *writerHarness) update(t *testing.T, folder string) error {
	t.Helper()
	at := domainshare.FolderRef{Vault: testVault, Folder: folder, Missing: domainshare.ErrNotShared}
	_, err := NewWriter(h.deps).Change(t.Context(), at, func(root domainshare.Root) (domainshare.LogDraft, error) {
		return domainshare.LogDraft{Kind: domainshare.LogUpdate, Epoch: root.Epoch, Key: h.key, Folder: root.Folder, Body: domainshare.OwnerBody{Folder: root.Folder}}, nil
	})
	return err
}

func (h *writerHarness) checkName(t *testing.T, entry *domainshare.LogEntry, want string) {
	t.Helper()
	body, err := syncformat.New().OpenBody(h.key, h.shareID, 0, entry.ShareBody)
	if err != nil || body.Name != want {
		t.Errorf("share body = (%+v, %v), want the name %s", body, err, want)
	}
}

func TestSign_CommitsTheFirstEntryToItsKeyAndNamesTheFolder(t *testing.T) {
	t.Parallel()
	h := newWriterHarness()

	entry, err := h.signAt(t, 1, domainshare.LogDraft{Kind: domainshare.LogCreate, Folder: "Work/Specs", Body: domainshare.OwnerBody{Key: h.key[:]}})

	if err != nil {
		t.Fatal(err)
	}
	if entry.PrevHash != nil || h.links.reads != 0 {
		t.Errorf("previous hash = %x after %d reads of the link, want none of both", entry.PrevHash, h.links.reads)
	}
	if !domainshare.IsCommittedKey(h.key, h.shareID, 0, entry.KeyCommitment) {
		t.Errorf("commitment = %x, want the one to the key", entry.KeyCommitment)
	}
	h.checkName(t, entry, "Specs")
}

func TestSign_LinksALaterEntryAndNamesTheRootAfterTheVault(t *testing.T) {
	t.Parallel()
	h := newWriterHarness()

	entry, err := h.signAt(t, 2, domainshare.LogDraft{Kind: domainshare.LogUpdate})

	if err != nil {
		t.Fatal(err)
	}
	if want := [32]byte{0xab}; !bytes.Equal(entry.PrevHash, want[:]) || h.links.reads != 1 {
		t.Errorf("previous hash = %x after %d reads of the link, want %x after one", entry.PrevHash, h.links.reads, want)
	}
	if entry.KeyCommitment != nil {
		t.Errorf("commitment = %x, want none on an update", entry.KeyCommitment)
	}
	h.checkName(t, entry, "My Vault")
}

func TestSign_ReturnsTheErrorOfEachStep(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		folder string
		change func(h *writerHarness)
		want   error
	}{
		{name: "seal the owner body", folder: "A", change: func(h *writerHarness) { h.crypto.SealErr = errFake }, want: errFake},
		{name: "read the link of the root", change: func(h *writerHarness) { h.links.err = errFake }, want: errFake},
		{name: "seal the share body", folder: "A", change: func(h *writerHarness) { h.deps.Random = bytes.NewReader(nil) }, want: io.EOF},
		{name: "read the identity", folder: "A", change: func(h *writerHarness) { h.identity.Err = errFake }, want: errFake},
		{name: "sign", folder: "A", change: func(h *writerHarness) { h.identity.SignErr = errFake }, want: errFake},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newWriterHarness()
			tt.change(h)

			if _, err := h.signAt(t, 1, domainshare.LogDraft{Kind: domainshare.LogCreate, Folder: tt.folder}); !errors.Is(err, tt.want) {
				t.Errorf("sign error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAppend_ReturnsTheAnswerOfTheServer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		isCommitted bool
		err         error
		want        error
	}{
		{name: "committed", isCommitted: true},
		{name: "another device was first", want: errMoved},
		{name: "a failure", err: errFake, want: errFake},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newWriterHarness()
			h.shares.commit = func(int) (bool, error) { return tt.isCommitted, tt.err }

			if err := NewWriter(h.deps).Append(t.Context(), &domainshare.LogEntry{ShareRootID: h.shareID}, nil, 0); !errors.Is(err, tt.want) {
				t.Errorf("append error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAppend_DropsTheWordsOfTheServerForAReaderNotAdded(t *testing.T) {
	t.Parallel()
	h := newWriterHarness()
	h.shares.commit = func(int) (bool, error) { return false, fmt.Errorf("wrapped: %w", domainshare.ErrReaderNotAdded) }

	err := NewWriter(h.deps).Append(t.Context(), &domainshare.LogEntry{ShareRootID: h.shareID}, nil, 0)

	if !errors.Is(err, domainshare.ErrReaderNotAdded) || err.Error() != domainshare.ErrReaderNotAdded.Error() {
		t.Errorf("append error = %v, want %v alone", err, domainshare.ErrReaderNotAdded)
	}
}

func TestChange_BuildsTheEntryAgainAfterAnotherDeviceWasFirst(t *testing.T) {
	t.Parallel()
	h := newWriterHarness()
	h.shares.commit = func(call int) (bool, error) { return call == 3, nil }

	if err := h.update(t, "Docs"); err != nil {
		t.Fatal(err)
	}
	if len(h.shares.appended) != 3 {
		t.Fatalf("entries sent = %d, want 3", len(h.shares.appended))
	}
	for _, entry := range h.shares.appended {
		if want := [32]byte{0xcd}; entry.Version != 2 || !bytes.Equal(entry.PrevHash, want[:]) {
			t.Errorf("entry = %+v, want version 2 after the head of the log", entry)
		}
	}
}

func TestChange_EndsAfterThreeTriesOrAnError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		folder    string
		change    func(h *writerHarness)
		want      error
		wantSends int
	}{
		{name: "another device is always first", folder: "Docs", want: domainshare.ErrLogBusy, wantSends: 3, change: func(h *writerHarness) {
			h.shares.commit = func(int) (bool, error) { return false, nil }
		}},
		{name: "the server fails", folder: "Docs", want: errFake, wantSends: 1, change: func(h *writerHarness) {
			h.shares.commit = func(int) (bool, error) { return false, errFake }
		}},
		{name: "the entry is not signed", folder: "Docs", want: errFake, change: func(h *writerHarness) { h.identity.SignErr = errFake }},
		{name: "the folder is not shared", folder: "Other", want: domainshare.ErrNotShared, change: func(*writerHarness) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newWriterHarness()
			tt.change(h)

			if err := h.update(t, tt.folder); !errors.Is(err, tt.want) || len(h.shares.appended) != tt.wantSends {
				t.Errorf("change = %v after %d entries, want %v after %d", err, len(h.shares.appended), tt.want, tt.wantSends)
			}
		})
	}
}

func TestChange_ReturnsTheErrorOfTheBuild(t *testing.T) {
	t.Parallel()
	h := newWriterHarness()
	at := domainshare.FolderRef{Vault: testVault, Folder: "Docs", Missing: domainshare.ErrNotShared}

	_, err := NewWriter(h.deps).Change(t.Context(), at, func(domainshare.Root) (domainshare.LogDraft, error) { return domainshare.LogDraft{}, errFake })

	if !errors.Is(err, errFake) || len(h.shares.appended) != 0 {
		t.Errorf("change = %v after %d entries, want %v and no entry", err, len(h.shares.appended), errFake)
	}
}
