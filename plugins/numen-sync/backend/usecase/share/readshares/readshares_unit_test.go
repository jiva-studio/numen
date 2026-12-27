package readshares

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
)

const testVault domain.VaultID = "vault-shares"

var errFake = errors.New("fake failure")

type fakeLinks struct {
	ports.Links
	link vaultlink.Link
	err  error
}

func (f *fakeLinks) ReadLink(context.Context, domain.VaultID) (vaultlink.Link, error) {
	return f.link, f.err
}

type fakeStates struct {
	ports.ShareStates
	states []domainshare.Progress
	err    error
}

func (f *fakeStates) ReadShareStates(context.Context, domain.VaultID) ([]domainshare.Progress, error) {
	return f.states, f.err
}

type fakeOwned struct{}

func (fakeOwned) ReadOwnedShares(context.Context) ([]domainshare.OwnedShare, error) { return nil, nil }

func (fakeOwned) WriteOwnedShares(context.Context, []domainshare.OwnedShare) error { return nil }

// fakeShares serves the summaries and the whole log of each share, and records the version each log is read after.
type fakeShares struct {
	ports.ShareOwner
	summaries []domainshare.Summary
	listErr   error
	logs      map[string][]*domainshare.LogEntry
	logErr    error
	chain     []byte
	sinces    []uint64
}

func (f *fakeShares) ListOwnedShares(context.Context) ([]domainshare.Summary, error) {
	return f.summaries, f.listErr
}

func (f *fakeShares) GetLog(_ context.Context, shareID []byte, since uint64) (domainshare.LogPage, error) {
	f.sinces = append(f.sinces, since)
	return domainshare.LogPage{Entries: f.logs[hex.EncodeToString(shareID)], OwnerChain: f.chain}, f.logErr
}

type sharesHarness struct {
	device   []byte
	remote   []byte
	links    *fakeLinks
	states   *fakeStates
	shares   *fakeShares
	format   *receivetest.LogFormat
	crypto   *receivetest.Crypto
	identity *receivetest.Identity
	use      *ReadShares
}

func newSharesHarness(t *testing.T) *sharesHarness {
	t.Helper()
	person := receivetest.NewPerson(t)
	h := &sharesHarness{
		device: person.Device.Public().Sign, remote: bytes.Repeat([]byte{0x33}, 16), states: &fakeStates{},
		shares: &fakeShares{logs: map[string][]*domainshare.LogEntry{}, chain: person.Chain.Bytes()},
		format: &receivetest.LogFormat{}, crypto: &receivetest.Crypto{},
	}
	h.links = &fakeLinks{link: vaultlink.Link{RemoteVaultID: hex.EncodeToString(h.remote), Kind: vaultlink.KindOwn}}
	h.identity = &receivetest.Identity{Pub: session.Identity{DeviceSignKey: h.device, Chain: person.Chain.Bytes()}}
	h.use = NewReadShares(Deps{
		Shares: h.shares, OwnedShares: fakeOwned{}, ShareFormat: h.format, Crypto: h.crypto, Identity: h.identity, Links: h.links, States: h.states,
		Positions: syncformat.New(), Codec: syncformat.New(), Random: rand.Reader,
	})
	return h
}

// addShare lists a share of the vault with the entries as its log.
func (h *sharesHarness) addShare(isClosed bool, entries ...*domainshare.LogEntry) {
	id := bytes.Clone(entries[0].ShareRootID)
	h.shares.logs[hex.EncodeToString(id)] = entries
	h.shares.summaries = append(h.shares.summaries, domainshare.Summary{ShareRootID: id, VaultID: h.remote, HeadVersion: uint64(len(entries)), IsClosed: isClosed})
}

func (h *sharesHarness) sign(entry *domainshare.LogEntry) {
	entry.Signature = receivetest.Sign(entry.AuthorKey, h.format.GetEntryMessage(entry))
}

func (h *sharesHarness) createEntry(t *testing.T, shareID []byte, folder string) *domainshare.LogEntry {
	t.Helper()
	key := [32]byte{7}
	commitment := domainshare.GetKeyCommitment(key, shareID, 0)
	entry := &domainshare.LogEntry{
		ShareRootID: shareID, VaultID: h.remote, Version: 1, Kind: domainshare.LogCreate, AuthorKey: h.device, KeyCommitment: commitment[:],
		OwnerBody: encodeBody(t, domainshare.OwnerBody{Folder: folder, Key: key[:]}),
	}
	h.sign(entry)
	return entry
}

func (h *sharesHarness) appendEntry(t *testing.T, prev *domainshare.LogEntry, kind domainshare.LogKind, folder string) *domainshare.LogEntry {
	t.Helper()
	prevID := h.format.GetEntryID(prev)
	entry := &domainshare.LogEntry{
		ShareRootID: prev.ShareRootID, Version: prev.Version + 1, PrevHash: prevID[:], Kind: kind, AuthorKey: h.device,
		OwnerBody: encodeBody(t, domainshare.OwnerBody{Folder: folder}),
	}
	h.sign(entry)
	return entry
}

func encodeBody(t *testing.T, body domainshare.OwnerBody) []byte {
	t.Helper()
	raw, err := syncformat.New().EncodeOwnerBody(body)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestGetRemote_ReturnsTheRemoteIDOfASyncedVault(t *testing.T) {
	t.Parallel()
	h := newSharesHarness(t)

	if got, err := h.use.GetRemote(t.Context(), testVault); err != nil || !bytes.Equal(got, h.remote) {
		t.Errorf("remote = (%x, %v), want %x", got, err, h.remote)
	}
}

func TestGetRemote_ReturnsTheErrorOfAVaultItCannotShare(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(links *fakeLinks)
		want   error
	}{
		{name: "not connected", change: func(links *fakeLinks) { links.err = vaultlink.ErrNotConnected }, want: domainshare.ErrNotConnected},
		{name: "a link that cannot be read", change: func(links *fakeLinks) { links.err = errFake }, want: errFake},
		{name: "received", change: func(links *fakeLinks) { links.link.Kind = vaultlink.KindReceived }, want: domainshare.ErrReceivedVault},
		{name: "an odd remote id", change: func(links *fakeLinks) { links.link.RemoteVaultID = "abc" }, want: hex.ErrLength},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newSharesHarness(t)
			tt.change(h.links)

			if _, err := h.use.GetRemote(t.Context(), testVault); !errors.Is(err, tt.want) {
				t.Errorf("remote error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestReadShares_ReturnsNoneForAVaultThatIsNotItsOwn(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(links *fakeLinks)
	}{
		{name: "not connected", change: func(links *fakeLinks) { links.err = vaultlink.ErrNotConnected }},
		{name: "received", change: func(links *fakeLinks) { links.link.Kind = vaultlink.KindReceived }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newSharesHarness(t)
			h.shares.listErr = errFake
			tt.change(h.links)

			if roots, err := h.use.Execute(t.Context(), testVault); err != nil || roots != nil {
				t.Errorf("shares = (%+v, %v), want none and no error", roots, err)
			}
		})
	}
}

func TestReadShares_ReturnsTheErrorOfWhatItReads(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(h *sharesHarness)
	}{
		{name: "the link", change: func(h *sharesHarness) { h.links.err = errFake }},
		{name: "the shares of the account", change: func(h *sharesHarness) { h.shares.listErr = errFake }},
		{name: "the states of the shares", change: func(h *sharesHarness) { h.states.err = errFake }},
		{name: "the identity", change: func(h *sharesHarness) { h.identity.Err = errFake }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newSharesHarness(t)
			tt.change(h)

			if _, err := h.use.Execute(t.Context(), testVault); !errors.Is(err, errFake) {
				t.Errorf("shares error = %v, want %v", err, errFake)
			}
		})
	}
}

func TestReadShares_ReturnsTheSharesOfTheVaultWithTheirPhase(t *testing.T) {
	t.Parallel()
	h := newSharesHarness(t)
	docs, notes := bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{2}, 16)
	h.shares.summaries = []domainshare.Summary{{ShareRootID: []byte("ignored"), VaultID: []byte{9, 9, 9, 9}, HeadVersion: 1}}
	created := h.createEntry(t, docs, "/Docs/")
	h.addShare(false, created, h.appendEntry(t, created, domainshare.LogClose, ""))
	h.addShare(true, h.createEntry(t, notes, "Notes"))
	h.states.states = []domainshare.Progress{{ShareRootID: hex.EncodeToString(docs), Phase: domainshare.PhaseCreated}}

	roots, err := h.use.Execute(t.Context(), testVault)

	if err != nil || len(roots) != 2 {
		t.Fatalf("shares = (%+v, %v), want the two of the vault", roots, err)
	}
	if roots[0].Folder != "Docs" || roots[0].Version != 2 || !roots[0].IsClosed || roots[0].Phase != domainshare.PhaseCreated {
		t.Errorf("first share = %+v, want Docs closed by its log at version 2, only created", roots[0])
	}
	if roots[1].Folder != "Notes" || roots[1].Version != 1 || !roots[1].IsClosed || roots[1].Phase != domainshare.PhaseActive {
		t.Errorf("second share = %+v, want Notes closed by the list at version 1, active", roots[1])
	}
}

func TestReadRemote_FollowsTheWholeLogOfAShareItHasNoStateOf(t *testing.T) {
	t.Parallel()
	h := newSharesHarness(t)
	created := h.createEntry(t, bytes.Repeat([]byte{1}, 16), "A")
	renamed := h.appendEntry(t, created, domainshare.LogUpdate, "B")
	h.addShare(false, created, renamed, h.appendEntry(t, renamed, domainshare.LogUpdate, "C"))

	roots, err := h.use.ReadRemote(t.Context(), h.remote)

	if err != nil || len(roots) != 1 {
		t.Fatalf("shares = (%+v, %v), want one", roots, err)
	}
	if roots[0].Version != 3 || roots[0].Folder != "C" || len(h.shares.sinces) != 1 || h.shares.sinces[0] != 0 {
		t.Errorf("share = %+v read after versions %v, want version 3 in C read after 0", roots[0], h.shares.sinces)
	}
}

func TestReadRemote_ReturnsTheErrorOfALogItCannotFollow(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(h *sharesHarness, entry *domainshare.LogEntry)
		want   error
	}{
		{name: "the read fails", change: func(h *sharesHarness, _ *domainshare.LogEntry) { h.shares.logErr = errFake }, want: errFake},
		{name: "an empty log", change: func(h *sharesHarness, _ *domainshare.LogEntry) { clear(h.shares.logs) }, want: errNoHead},
		{name: "an owner body that does not open", change: func(h *sharesHarness, _ *domainshare.LogEntry) { h.crypto.OpenErr = errFake }, want: errFake},
		{name: "an owner body that does not read", change: func(h *sharesHarness, entry *domainshare.LogEntry) {
			entry.OwnerBody = []byte("{bad-json")
			h.sign(entry)
		}, want: domainshare.ErrDamagedLog},
		{name: "a malformed entry", change: func(h *sharesHarness, _ *domainshare.LogEntry) { h.format.CheckErr = errFake }, want: domainshare.ErrDamagedLog},
		{name: "another share", change: func(h *sharesHarness, entry *domainshare.LogEntry) {
			entry.ShareRootID = []byte("other-share-id00")
			h.sign(entry)
		}, want: domainshare.ErrDamagedLog},
		{name: "a short signature", change: func(_ *sharesHarness, entry *domainshare.LogEntry) {
			entry.Signature = make([]byte, 63)
		}, want: domainshare.ErrDamagedLog},
		{name: "a device of nobody", change: func(h *sharesHarness, entry *domainshare.LogEntry) {
			entry.AuthorKey = make([]byte, 32)
			h.sign(entry)
		}, want: domainshare.ErrDamagedLog},
		{name: "a changed signature", change: func(_ *sharesHarness, entry *domainshare.LogEntry) {
			entry.Signature[0] ^= 0xff
		}, want: domainshare.ErrDamagedLog},
		{name: "the commitment of another key", change: func(h *sharesHarness, entry *domainshare.LogEntry) {
			other := domainshare.GetKeyCommitment([32]byte{1}, entry.ShareRootID, 0)
			entry.KeyCommitment = other[:]
			h.sign(entry)
		}, want: domainshare.ErrDamagedLog},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newSharesHarness(t)
			entry := h.createEntry(t, bytes.Repeat([]byte{1}, 16), "A")
			h.addShare(false, entry)
			tt.change(h, entry)

			if _, err := h.use.ReadRemote(t.Context(), h.remote); !errors.Is(err, tt.want) {
				t.Errorf("shares error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestReadRemote_ReturnsTheErrorOfAChainThatDoesNotRead(t *testing.T) {
	t.Parallel()
	h := newSharesHarness(t)
	h.addShare(false, h.createEntry(t, bytes.Repeat([]byte{1}, 16), "A"))
	h.shares.chain = []byte("corrupt")

	if roots, err := h.use.ReadRemote(t.Context(), h.remote); err == nil {
		t.Errorf("shares = %+v, want an error", roots)
	}
}
