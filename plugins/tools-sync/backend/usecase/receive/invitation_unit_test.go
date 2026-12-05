package receive

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/invitation"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/receivetest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareapply"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/sharepull"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareverify"
)

var (
	errInvIdentity = errors.New("fake identity failure")
	errInvHost     = errors.New("fake host failure")
	errInvLink     = errors.New("fake link failure")
	errInvShare    = errors.New("fake share failure")
	errInvFolder   = errors.New("fake folder failure")
	errInvVaultAdd = errors.New("fake vault add failure")
	errInvVaultRm  = errors.New("fake vault remove failure")
	errInvLock     = errors.New("fake lock failure")
	errInvSeal     = errors.New("fake seal failure")
	errInvPage     = errors.New("fake page failure")
	errInvStatus   = errors.New("fake status failure")
)

type invShareReader struct {
	logEntries    []*domainshare.LogEntry
	logChain      []byte
	logSeal       *domainshare.ReaderSeal
	logErr        error
	logSinceCalls []uint64
	logShareIDs   [][]byte

	pages      []note.SharePage
	pageErr    error
	pageSinces []uint64
	pageCalls  int
}

func (f *invShareReader) GetLog(_ context.Context, shareID []byte, sinceVersion uint64) (domainshare.LogPage, error) {
	f.logShareIDs = append(f.logShareIDs, bytes.Clone(shareID))
	f.logSinceCalls = append(f.logSinceCalls, sinceVersion)
	if f.logErr != nil {
		return domainshare.LogPage{}, f.logErr
	}
	if sinceVersion == 0 {
		return domainshare.LogPage{Entries: slices.Clone(f.logEntries), OwnerChain: bytes.Clone(f.logChain), Seal: f.logSeal}, nil
	}
	var out []*domainshare.LogEntry
	for _, entry := range f.logEntries {
		if entry != nil && entry.Version > sinceVersion {
			out = append(out, entry)
		}
	}
	return domainshare.LogPage{Entries: out, OwnerChain: bytes.Clone(f.logChain), Seal: f.logSeal}, nil
}

func (f *invShareReader) GetSharePage(_ context.Context, _ []byte, sinceSeq uint64, _ uint32) (note.SharePage, error) {
	f.pageCalls++
	f.pageSinces = append(f.pageSinces, sinceSeq)
	if f.pageErr != nil {
		return note.SharePage{}, f.pageErr
	}
	idx := f.pageCalls - 1
	if idx < len(f.pages) {
		return f.pages[idx], nil
	}
	return note.SharePage{Changes: nil, NextSeq: sinceSeq, HasMore: false}, nil
}

func (f *invShareReader) GetShareBlob(_ context.Context, _, _ []byte) ([]byte, error) {
	return nil, errInvShare
}

type invHost struct {
	vaults    []domain.Vault
	vaultsErr error
	files     *receivetest.Files
}

func (f *invHost) GetVaults(_ context.Context) ([]domain.Vault, error) {
	if f.vaultsErr != nil {
		return nil, f.vaultsErr
	}
	return slices.Clone(f.vaults), nil
}

func (f *invHost) GetFiles(_ domain.VaultID) ports.Files         { return f.files }
func (f *invHost) GetAbsent(_ domain.VaultID) ports.Absent       { return nil }
func (f *invHost) GetTransfers(_ domain.VaultID) ports.Transfers { return nil }
func (f *invHost) Store(_ domain.VaultID) ports.Store            { return nil }

type invLinks struct {
	byVault     map[domain.VaultID]vaultlink.Link
	readErr     map[domain.VaultID]error
	writeErr    error
	updateErr   error
	writeCalls  int
	updateCalls int
}

func (f *invLinks) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if err, ok := f.readErr[id]; ok {
		return vaultlink.Link{}, err
	}
	link, ok := f.byVault[id]
	if !ok {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (f *invLinks) WriteLink(_ context.Context, id domain.VaultID, link vaultlink.Link) error {
	f.writeCalls++
	if f.writeErr != nil {
		return f.writeErr
	}
	if f.byVault == nil {
		f.byVault = map[domain.VaultID]vaultlink.Link{}
	}
	f.byVault[id] = link
	return nil
}

func (f *invLinks) UpdateLink(_ context.Context, id domain.VaultID, change func(*vaultlink.Link) error) error {
	f.updateCalls++
	if f.updateErr != nil {
		return f.updateErr
	}
	link := f.byVault[id]
	if err := change(&link); err != nil {
		return err
	}
	if f.byVault == nil {
		f.byVault = map[domain.VaultID]vaultlink.Link{}
	}
	f.byVault[id] = link
	return nil
}

type invFolders struct {
	folder   ports.ReceivedFolder
	err      error
	gotNames []string
}

func (f *invFolders) MakeReceivedFolder(_ context.Context, name string) (ports.ReceivedFolder, error) {
	f.gotNames = append(f.gotNames, name)
	if f.err != nil {
		return ports.ReceivedFolder{}, f.err
	}
	if f.folder.Name == "" {
		return ports.ReceivedFolder{Path: "/received/" + name, Name: name}, nil
	}
	return f.folder, nil
}

type invVaultList struct {
	added        domain.Vault
	addErr       error
	addCalls     int
	gotPath      string
	gotName      string
	gotManagedBy string
	removed      []domain.VaultID
	removeErr    error
	removeCtxErr error
}

func (f *invVaultList) AddManagedVault(_ context.Context, path, name, managedBy string) (domain.Vault, error) {
	f.addCalls++
	f.gotPath = path
	f.gotName = name
	f.gotManagedBy = managedBy
	if f.addErr != nil {
		return domain.Vault{}, f.addErr
	}
	if f.added.ID == "" {
		return domain.Vault{ID: "vault-new", Name: name, Path: path}, nil
	}
	return f.added, nil
}

func (f *invVaultList) RemoveVault(ctx context.Context, id domain.VaultID) (string, error) {
	f.removed = append(f.removed, id)
	f.removeCtxErr = ctx.Err()
	if f.removeErr != nil {
		return "", f.removeErr
	}
	return string(id), nil
}

type invLocker struct {
	lockErr  error
	locked   []domain.VaultID
	unlocked []domain.VaultID
}

func (f *invLocker) LockVault(_ context.Context, id domain.VaultID) (func(), error) {
	if f.lockErr != nil {
		return nil, f.lockErr
	}
	f.locked = append(f.locked, id)
	return func() {
		f.unlocked = append(f.unlocked, id)
	}, nil
}

func (f *invLocker) IsLocked(_ domain.VaultID) bool { return false }

type invStatuses struct {
	byVault    map[domain.VaultID]ports.Status
	writeErr   error
	writeCalls int
}

func (f *invStatuses) ReadStatus(_ context.Context, id domain.VaultID) (ports.Status, error) {
	return f.byVault[id], nil
}

func (f *invStatuses) WriteStatus(_ context.Context, id domain.VaultID, status ports.Status) error {
	f.writeCalls++
	if f.writeErr != nil {
		return f.writeErr
	}
	if f.byVault == nil {
		f.byVault = map[domain.VaultID]ports.Status{}
	}
	f.byVault[id] = status
	return nil
}

type invClock struct {
	now time.Time
}

func (f *invClock) Now() time.Time                                { return f.now }
func (f *invClock) Wait(_ context.Context, _ time.Duration) error { return nil }

type invitationHarness struct {
	owner     receivetest.Person
	reader    receivetest.Person
	shareID   []byte
	vaultID   []byte
	logFormat *receivetest.LogFormat
	shares    *invShareReader
	crypto    *receivetest.Crypto
	box       *receivetest.Box
	identity  *receivetest.Identity
	host      *invHost
	links     *invLinks
	statuses  *invStatuses
	vaults    *invVaultList
	folders   *invFolders
	locker    *invLocker
	clock     *invClock
	deps      Deps
}

func newInvitationHarness(t *testing.T, shareName string) *invitationHarness {
	t.Helper()
	owner := receivetest.NewPerson(t)
	reader := receivetest.NewPerson(t)
	shareID := bytes.Repeat([]byte{0x31}, 16)
	vaultID := bytes.Repeat([]byte{0x42}, 16)
	var epochKey0 [32]byte
	for i := range epochKey0 {
		epochKey0[i] = byte(i + 10)
	}

	logFmt := &receivetest.LogFormat{}
	revFmt := &receivetest.ShareRevisionFormat{}

	createEntry := makeInvCreateEntry(logFmt, shareID, vaultID, epochKey0, owner.Device.Public().Sign)
	addEntry := makeInvAddReaderEntry(t, logFmt, createEntry, 0, epochKey0, reader.Chain.Root().Sign, owner.Device.Public().Sign, shareName)

	files := &receivetest.Files{
		Data:      map[string][]byte{},
		Stats:     map[string]domain.FileStat{},
		ReadErr:   map[string]error{},
		CreateErr: map[string]error{},
		WriteErr:  map[string]error{},
	}
	notes := &receivetest.Notes{Files: files}
	shares := &invShareReader{
		logEntries: []*domainshare.LogEntry{createEntry, addEntry},
		logChain:   owner.Chain.Bytes(),
		logSeal:    newInvSeal(0, epochKey0),
	}
	crypto := &receivetest.Crypto{}
	box := &receivetest.Box{}
	ident := &receivetest.Identity{
		Pub: session.Identity{
			DeviceSignKey: reader.Device.Public().Sign,
			Chain:         reader.Chain.Bytes(),
		},
	}
	host := &invHost{files: files}
	links := &invLinks{byVault: map[domain.VaultID]vaultlink.Link{}, readErr: map[domain.VaultID]error{}}
	records := &receivetest.Records{}
	statuses := &invStatuses{byVault: map[domain.VaultID]ports.Status{}}
	vaults := &invVaultList{}
	folders := &invFolders{}
	locker := &invLocker{}
	clock := &invClock{now: time.Date(2026, time.November, 25, 10, 30, 0, 0, time.UTC)}

	noteHost := &receivetest.NoteHost{Notes: notes}
	runs := shareRuns{host: host, notes: noteHost, shares: shares, opener: &receivetest.BlobOpener{}, records: records, format: revFmt}
	deps := Deps{
		Identity: ident, Host: host, Links: links, Statuses: statuses,
		Invitations: invitation.NewReader(invitation.Deps{Identity: ident, Host: host, Links: links, Shares: shares, Box: box, ShareFormat: logFmt}),
		Pull: sharepull.NewPullShare(sharepull.Deps{
			Shares: shares, ShareFormat: logFmt, RevisionFormat: revFmt, Crypto: crypto, Box: box, Identity: ident, Links: links, Records: records, Runs: runs,
		}),
		Crypto: crypto, Folders: folders, Vaults: vaults, Locker: locker, Clock: clock,
	}

	return &invitationHarness{
		owner:     owner,
		reader:    reader,
		shareID:   shareID,
		vaultID:   vaultID,
		logFormat: logFmt,
		shares:    shares,
		crypto:    crypto,
		box:       box,
		identity:  ident,
		host:      host,
		links:     links,
		statuses:  statuses,
		vaults:    vaults,
		folders:   folders,
		locker:    locker,
		clock:     clock,
		deps:      deps,
	}
}

func (h *invitationHarness) invitationText() string {
	return domainshare.NewInvitation(domainshare.Invitation{
		ShareRootID:       h.shareID,
		ReaderFingerprint: h.reader.Chain.Root().Fingerprint(),
		OwnerChain:        h.owner.Chain.Bytes(),
	})
}

func newInvSeal(epoch uint32, key [32]byte) *domainshare.ReaderSeal {
	return &domainshare.ReaderSeal{Epoch: epoch, Sealed: append(binary.BigEndian.AppendUint32(nil, epoch), key[:]...)}
}

func makeInvCreateEntry(logFmt *receivetest.LogFormat, shareID, vaultID []byte, epochKey [32]byte, authorKey []byte) *domainshare.LogEntry {
	commitment := domainshare.GetKeyCommitment(epochKey, shareID, 0)
	entry := &domainshare.LogEntry{
		ShareRootID:   shareID,
		VaultID:       vaultID,
		Version:       1,
		Epoch:         0,
		Kind:          domainshare.LogCreate,
		AuthorKey:     authorKey,
		KeyCommitment: commitment[:],
	}
	entry.Signature = receivetest.Sign(entry.AuthorKey, logFmt.GetEntryMessage(entry))
	return entry
}

func makeInvAddReaderEntry(t *testing.T, logFmt *receivetest.LogFormat, prev *domainshare.LogEntry, epoch uint32, epochKey [32]byte, readerRoot, authorKey []byte, name string) *domainshare.LogEntry {
	t.Helper()
	prevID := logFmt.GetEntryID(prev)
	var shareBody []byte
	if name != "" {
		var err error
		shareBody, err = domainshare.SealBody(rand.Reader, epochKey, prev.ShareRootID, epoch, domainshare.Body{Name: name})
		if err != nil {
			t.Fatal(err)
		}
	}
	entry := &domainshare.LogEntry{
		ShareRootID: prev.ShareRootID,
		VaultID:     prev.VaultID,
		PrevHash:    prevID[:],
		SubjectKey:  readerRoot,
		AuthorKey:   authorKey,
		Version:     prev.Version + 1,
		Epoch:       epoch,
		Kind:        domainshare.LogAddReader,
		ShareBody:   shareBody,
	}
	entry.Signature = receivetest.Sign(entry.AuthorKey, logFmt.GetEntryMessage(entry))
	return entry
}

func makeInvRemoveReaderEntry(logFmt *receivetest.LogFormat, prev *domainshare.LogEntry, epoch uint32, epochKey [32]byte, subjectKey, authorKey []byte) *domainshare.LogEntry {
	prevID := logFmt.GetEntryID(prev)
	commitment := domainshare.GetKeyCommitment(epochKey, prev.ShareRootID, epoch)
	entry := &domainshare.LogEntry{
		ShareRootID:   prev.ShareRootID,
		VaultID:       prev.VaultID,
		PrevHash:      prevID[:],
		SubjectKey:    subjectKey,
		AuthorKey:     authorKey,
		Version:       prev.Version + 1,
		Epoch:         epoch,
		Kind:          domainshare.LogRemoveReader,
		KeyCommitment: commitment[:],
	}
	entry.Signature = receivetest.Sign(entry.AuthorKey, logFmt.GetEntryMessage(entry))
	return entry
}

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

func TestAcceptInvitation_ReceivesNewShareAndRunsFirstPass(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	h := newInvitationHarness(t, "Team/Docs")
	h.folders.folder = ports.ReceivedFolder{Path: "/vaults/Team_Docs", Name: "Team_Docs"}
	h.vaults.added = domain.Vault{ID: "vault-42", Name: "Team_Docs", Path: "/vaults/Team_Docs"}

	accepted, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if accepted.VaultID != "vault-42" || accepted.Name != "Team_Docs" {
		t.Fatalf("accepted = %+v, want VaultID=vault-42 Name=Team_Docs", accepted)
	}
	if len(h.folders.gotNames) != 1 || h.folders.gotNames[0] != "Team_Docs" {
		t.Fatalf("folder names = %v, want [Team_Docs]", h.folders.gotNames)
	}
	if h.vaults.gotPath != "/vaults/Team_Docs" || h.vaults.gotName != "Team_Docs" || h.vaults.gotManagedBy != domainshare.PluginID {
		t.Fatalf("AddManagedVault got (%q, %q, %q)", h.vaults.gotPath, h.vaults.gotName, h.vaults.gotManagedBy)
	}
	if len(h.locker.locked) != 1 || h.locker.locked[0] != "vault-42" || len(h.locker.unlocked) != 1 || h.locker.unlocked[0] != "vault-42" {
		t.Fatalf("locker locked=%v unlocked=%v", h.locker.locked, h.locker.unlocked)
	}
	if h.links.writeCalls != 1 {
		t.Fatalf("link writeCalls = %d, want 1", h.links.writeCalls)
	}
	link, ok := h.links.byVault["vault-42"]
	if !ok || link.Kind != vaultlink.KindReceived || link.Received == nil {
		t.Fatalf("written link = %+v", link)
	}
	if link.CatalogName != "Team/Docs" || link.ServerSeq != 0 {
		t.Fatalf("link CatalogName=%q ServerSeq=%d", link.CatalogName, link.ServerSeq)
	}
	rec := link.Received
	wantHeadID := h.logFormat.GetEntryID(h.shares.logEntries[1])
	if rec.ShareRootID != hex.EncodeToString(h.shareID) ||
		!bytes.Equal(rec.OwnerRoot, h.owner.Chain.Root().Sign) ||
		!bytes.Equal(rec.OwnerChain, h.owner.Chain.Bytes()) ||
		rec.ServerVersion != 2 ||
		!bytes.Equal(rec.HeadID, wantHeadID[:]) ||
		!bytes.Equal(rec.VaultID, h.vaultID) ||
		rec.Epoch != 0 ||
		rec.Name != "Team/Docs" ||
		rec.IsEnded {
		t.Fatalf("unexpected ShareRecord: %+v", rec)
	}
	if !bytes.Equal(h.crypto.LastCtx, vaultlink.GetStateKeyContext(h.shareID)) {
		t.Fatalf("crypto context mismatch")
	}
	if h.statuses.writeCalls != 1 {
		t.Fatalf("status writeCalls = %d, want 1", h.statuses.writeCalls)
	}
	st := h.statuses.byVault["vault-42"]
	if !st.LastSyncedAt.Equal(h.clock.now) || st.ConflictCount != 0 {
		t.Fatalf("status = %+v, want LastSyncedAt=%v ConflictCount=0", st, h.clock.now)
	}
}

func TestAcceptInvitation_ValidationAndReceiveErrorPaths(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	t.Run("open error", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, "bad")
		if !errors.Is(err, domainshare.ErrBadCode) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrBadCode)
		}
	})

	t.Run("findReceivedLink error", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.host.vaultsErr = errInvHost
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvHost) {
			t.Fatalf("err = %v, want %v", err, errInvHost)
		}
	})

	t.Run("already received active share returns ErrAlreadyReceived", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.host.vaults = []domain.Vault{{ID: "v1", Name: "Docs"}}
		h.links.byVault["v1"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   h.owner.Chain.Root().Sign,
				IsEnded:     false,
			},
		}
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrAlreadyReceived) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrAlreadyReceived)
		}
	})

	t.Run("existing link with different owner returns ErrOwnerChanged", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		otherOwner := receivetest.NewPerson(t)
		h.host.vaults = []domain.Vault{{ID: "v1", Name: "Docs"}}
		h.links.byVault["v1"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   otherOwner.Chain.Root().Sign,
				IsEnded:     true,
			},
		}
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrOwnerChanged) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrOwnerChanged)
		}
	})

	t.Run("follow error stops before folder creation", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.shares.logErr = domainshare.ErrNoShare
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, domainshare.ErrUnknownShare) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrUnknownShare)
		}
		if len(h.folders.gotNames) != 0 {
			t.Fatalf("expected no folder creation on follow error")
		}
	})

	t.Run("MakeReceivedFolder error", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.folders.err = errInvFolder
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvFolder) {
			t.Fatalf("err = %v, want %v", err, errInvFolder)
		}
		if h.vaults.addCalls != 0 {
			t.Fatalf("expected no AddManagedVault call")
		}
	})

	t.Run("AddManagedVault error", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.addErr = errInvVaultAdd
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvVaultAdd) {
			t.Fatalf("err = %v, want %v", err, errInvVaultAdd)
		}
	})

	t.Run("LockVault error drops vault using uncanceled context", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-drop", Name: "Docs"}
		h.locker.lockErr = errInvLock

		canceledCtx, cancel := context.WithCancel(ctx)
		cancel()
		_, err := NewAcceptInvitation(h.deps).Execute(canceledCtx, h.invitationText())
		if !errors.Is(err, errInvLock) {
			t.Fatalf("err = %v, want %v", err, errInvLock)
		}
		if len(h.vaults.removed) != 1 || h.vaults.removed[0] != "v-drop" {
			t.Fatalf("removed = %v, want [v-drop]", h.vaults.removed)
		}
		if h.vaults.removeCtxErr != nil {
			t.Fatalf("RemoveVault received canceled ctx: %v", h.vaults.removeCtxErr)
		}
	})

	t.Run("LockVault error joins RemoveVault error", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-drop", Name: "Docs"}
		h.locker.lockErr = errInvLock
		h.vaults.removeErr = errInvVaultRm

		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvLock) || !errors.Is(err, errInvVaultRm) {
			t.Fatalf("err = %v, want joined lock and remove errors", err)
		}
		if !strings.Contains(err.Error(), "remove the vault of the share") {
			t.Fatalf("err = %q, want remove vault context", err.Error())
		}
	})

	t.Run("SealData error drops vault and unlocks", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-seal", Name: "Docs"}
		h.crypto.SealErr = errInvSeal

		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvSeal) || !strings.Contains(err.Error(), "seal the keys of the share") {
			t.Fatalf("err = %v, want wrapped %v", err, errInvSeal)
		}
		if len(h.vaults.removed) != 1 || h.vaults.removed[0] != "v-seal" {
			t.Fatalf("removed = %v, want [v-seal]", h.vaults.removed)
		}
		if len(h.locker.unlocked) != 1 {
			t.Fatalf("expected vault unlock on seal error")
		}
	})

	t.Run("WriteLink error drops vault and unlocks", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-write", Name: "Docs"}
		h.links.writeErr = errInvLink

		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvLink) {
			t.Fatalf("err = %v, want %v", err, errInvLink)
		}
		if len(h.vaults.removed) != 1 || h.vaults.removed[0] != "v-write" {
			t.Fatalf("removed = %v, want [v-write]", h.vaults.removed)
		}
		if len(h.locker.unlocked) != 1 {
			t.Fatalf("expected vault unlock on WriteLink error")
		}
	})

	t.Run("first pass pull error does not drop vault and skips status write", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-pull", Name: "Docs"}
		h.shares.pageErr = errInvPage

		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvPage) {
			t.Fatalf("err = %v, want %v", err, errInvPage)
		}
		if len(h.vaults.removed) != 0 {
			t.Fatalf("unexpected RemoveVault after pull error: %v", h.vaults.removed)
		}
		if h.statuses.writeCalls != 0 {
			t.Fatalf("status writeCalls = %d, want 0", h.statuses.writeCalls)
		}
	})

	t.Run("first pass WriteStatus error propagates", func(t *testing.T) {
		h := newInvitationHarness(t, "Docs")
		h.vaults.added = domain.Vault{ID: "v-status", Name: "Docs"}
		h.statuses.writeErr = errInvStatus

		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvStatus) {
			t.Fatalf("err = %v, want %v", err, errInvStatus)
		}
	})
}

func TestAcceptInvitation_RejoinsEndedSharePreservingHistoryAndResettingServerSeq(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	h := newInvitationHarness(t, "Rejoined/Docs")
	// Log: create (1) -> add reader (2) -> remove reader (3) -> re-add reader at epoch 1 (4).
	var epochKey1 [32]byte
	for i := range epochKey1 {
		epochKey1[i] = byte(i + 50)
	}
	removeEntry := makeInvRemoveReaderEntry(h.logFormat, h.shares.logEntries[1], 1, epochKey1, h.reader.Chain.Root().Sign, h.owner.Device.Public().Sign)
	reAddEntry := makeInvAddReaderEntry(t, h.logFormat, removeEntry, 1, epochKey1, h.reader.Chain.Root().Sign, h.owner.Device.Public().Sign, "Rejoined/Docs")
	h.shares.logEntries = append(h.shares.logEntries, removeEntry, reAddEntry)
	h.shares.logSeal = newInvSeal(1, epochKey1)

	priorSeen := map[string]vaultlink.SeenRevision{
		"file-1": {RevID: []byte("rev-1"), Version: 7},
	}
	h.host.vaults = []domain.Vault{{ID: "v-rejoin", Name: "OldName"}}
	h.links.byVault["v-rejoin"] = vaultlink.Link{
		Kind:        vaultlink.KindReceived,
		CatalogName: "OldName",
		ServerSeq:   42,
		Received: &vaultlink.ShareRecord{
			ShareRootID: hex.EncodeToString(h.shareID),
			OwnerRoot:   h.owner.Chain.Root().Sign,
			Name:        "OldName",
			IsEnded:     true,
			Seen:        priorSeen,
		},
	}

	accepted, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if accepted.VaultID != "v-rejoin" || accepted.Name != "Rejoined_Docs" {
		t.Fatalf("accepted = %+v, want VaultID=v-rejoin Name=Rejoined_Docs", accepted)
	}
	if h.vaults.addCalls != 0 || len(h.folders.gotNames) != 0 {
		t.Fatalf("rejoin must not create folder or vault: addCalls=%d folders=%d", h.vaults.addCalls, len(h.folders.gotNames))
	}
	if len(h.locker.locked) != 1 || len(h.locker.unlocked) != 1 {
		t.Fatalf("locker locked=%v unlocked=%v", h.locker.locked, h.locker.unlocked)
	}
	if len(h.shares.pageSinces) == 0 || h.shares.pageSinces[0] != 0 {
		t.Fatalf("pageSinces = %v, want first pull from ServerSeq 0", h.shares.pageSinces)
	}
	updated := h.links.byVault["v-rejoin"]
	if updated.CatalogName != "Rejoined/Docs" || updated.ServerSeq != 0 || updated.Received.IsEnded {
		t.Fatalf("updated link = %+v", updated)
	}
	if updated.Received.ServerVersion != 4 || updated.Received.Epoch != 1 {
		t.Fatalf("ServerVersion=%d Epoch=%d, want 4 and 1", updated.Received.ServerVersion, updated.Received.Epoch)
	}
	if gotSeen, ok := updated.Received.Seen["file-1"]; !ok || gotSeen.Version != 7 || !bytes.Equal(gotSeen.RevID, []byte("rev-1")) {
		t.Fatalf("Seen not preserved: %+v", updated.Received.Seen)
	}
	if h.statuses.writeCalls != 1 {
		t.Fatalf("status writeCalls = %d, want 1", h.statuses.writeCalls)
	}
}

func TestAcceptInvitation_RejoinErrorPathsAndNilFreshReceived(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	setupEnded := func(t *testing.T) *invitationHarness {
		t.Helper()
		h := newInvitationHarness(t, "RejoinDocs")
		h.host.vaults = []domain.Vault{{ID: "v-rejoin", Name: "RejoinDocs"}}
		h.links.byVault["v-rejoin"] = vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID: hex.EncodeToString(h.shareID),
				OwnerRoot:   h.owner.Chain.Root().Sign,
				IsEnded:     true,
			},
		}
		return h
	}

	t.Run("LockVault error", func(t *testing.T) {
		h := setupEnded(t)
		h.locker.lockErr = errInvLock
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvLock) {
			t.Fatalf("err = %v, want %v", err, errInvLock)
		}
		if h.links.updateCalls != 0 {
			t.Fatalf("updateCalls = %d, want 0", h.links.updateCalls)
		}
	})

	t.Run("UpdateLink error", func(t *testing.T) {
		h := setupEnded(t)
		h.links.updateErr = errInvLink
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvLink) {
			t.Fatalf("err = %v, want %v", err, errInvLink)
		}
		if len(h.locker.unlocked) != 1 {
			t.Fatalf("expected unlock after UpdateLink error")
		}
	})

	t.Run("SealData error inside UpdateLink", func(t *testing.T) {
		h := setupEnded(t)
		h.crypto.SealErr = errInvSeal
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvSeal) {
			t.Fatalf("err = %v, want %v", err, errInvSeal)
		}
		if len(h.locker.unlocked) != 1 {
			t.Fatalf("expected unlock after SealData error")
		}
	})

	t.Run("first pass error during rejoin", func(t *testing.T) {
		h := setupEnded(t)
		h.shares.pageErr = errInvPage
		_, err := NewAcceptInvitation(h.deps).Execute(ctx, h.invitationText())
		if !errors.Is(err, errInvPage) {
			t.Fatalf("err = %v, want %v", err, errInvPage)
		}
	})

	t.Run("joinAgain handles nil fresh.Received inside UpdateLink", func(t *testing.T) {
		h := setupEnded(t)
		uc := NewAcceptInvitation(h.deps)
		o, err := h.deps.Invitations.Open(ctx, h.invitationText())
		if err != nil {
			t.Fatal(err)
		}
		read, err := h.deps.Invitations.Follow(ctx, o)
		if err != nil {
			t.Fatal(err)
		}
		// Replace stored link with Received == nil before joinAgain calls UpdateLink.
		h.links.byVault["v-rejoin"] = vaultlink.Link{Kind: vaultlink.KindReceived, Received: nil}
		o.VaultID = "v-rejoin"
		accepted, err := uc.joinAgain(ctx, o, read)
		if err != nil {
			t.Fatalf("joinAgain: %v", err)
		}
		if accepted.VaultID != "v-rejoin" || h.links.byVault["v-rejoin"].Received == nil || h.links.byVault["v-rejoin"].Received.Seen != nil {
			t.Fatalf("unexpected rejoin result: accepted=%+v link=%+v", accepted, h.links.byVault["v-rejoin"])
		}
	})
}

// shareRuns builds the applier of each pull of a received share over the fakes, the way the backend builds it.
type shareRuns struct {
	host    ports.Host
	notes   ports.NoteHost
	shares  ports.ShareReader
	opener  ports.BlobOpener
	records ports.Records
	format  note.ShareRevisionFormat
}

func (r shareRuns) Build(state sharepull.RunState) sharepull.Applier {
	verifier := shareverify.NewVerifier(r.format, shareverify.Share{
		RootID: state.ShareRootID, VaultID: state.Received.VaultID, Epoch: state.Received.Epoch, Authors: state.Authors, Keys: state.Keys,
	})
	return shareapply.NewApplier(
		shareapply.Deps{Files: r.host.GetFiles(state.VaultID), Notes: r.notes, Blobs: r.shares, Opener: r.opener, Records: r.records},
		shareapply.Target{VaultID: state.VaultID, ShareRootID: state.ShareRootID, Received: state.Received}, verifier, state.Records, state.Progress,
	)
}
