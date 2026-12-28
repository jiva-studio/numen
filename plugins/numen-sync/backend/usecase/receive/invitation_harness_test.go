package receive

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/receive/invitation"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/receive/sharepull"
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

func (f *invShareReader) GetShareBlob(_ context.Context, _, _ []byte, _ int64) ([]byte, error) {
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

func (f *invLocker) LockPass(ctx context.Context, id domain.VaultID) (context.Context, func(), error) {
	unlock, err := f.LockVault(ctx, id)
	return ctx, unlock, err
}

func (f *invLocker) CancelAndLock(ctx context.Context, id domain.VaultID) (func(), error) {
	return f.LockVault(ctx, id)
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
		Invitations: invitation.NewReader(invitation.Deps{Identity: ident, Host: host, Links: links, Shares: shares, Box: box, Codec: syncformat.New(), ShareFormat: logFmt}),
		Pull: sharepull.NewPullShare(sharepull.Deps{
			Shares: shares, ShareFormat: logFmt, RevisionFormat: revFmt, Crypto: crypto, Box: box, Codec: syncformat.New(), Identity: ident, Links: links, Records: records, Runs: runs,
		}),
		Crypto: crypto, Folders: folders, Vaults: vaults, Locker: locker, Clock: clock, Codec: syncformat.New(),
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
		shareBody, err = syncformat.New().SealBody(rand.Reader, epochKey, prev.ShareRootID, epoch, domainshare.Body{Name: name})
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
