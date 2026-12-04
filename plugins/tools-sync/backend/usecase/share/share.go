package share

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	maxTries  = 3
	idSize    = 16
	keySize   = 32
	batchSize = 100
)

var (
	errMoved       = errors.New("another device appended to the share log first")
	errNoKey       = errors.New("the share has no key for its epoch")
	errNoHead      = errors.New("the share log has no entry at its head")
	errUnknownKind = errors.New("the server refused a rewrap with a conflict that has no answer")
)

// Deps are what the use cases of sharing need.
type Deps struct {
	Shares         ports.ShareOwner
	ReaderChains   ports.ReaderChains
	OwnedShares    ports.OwnedShares
	ShareFormat    domainshare.LogFormat
	RevisionFormat note.RevisionFormat
	Revisions      ports.RevisionHistory
	Chain          ports.Chain
	Crypto         ports.Crypto
	Identity       ports.Identity
	Links          ports.Links
	States         ports.ShareStates
	Health         ports.Health
	Clock          ports.Clock
	Random         io.Reader
}

type base struct{ deps Deps }

// ref names the folder of a vault. missing is what a use case answers for a folder that is not shared.
type ref struct {
	vault   domain.VaultID
	folder  string
	missing error
}

func (b base) getRemote(ctx context.Context, id domain.VaultID) ([]byte, error) {
	link, err := b.deps.Links.ReadLink(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return nil, domainshare.ErrNotConnected
	}
	if err != nil {
		return nil, err
	}
	if link.Kind == vaultlink.KindReceived {
		return nil, domainshare.ErrReceivedVault
	}
	remote, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return nil, fmt.Errorf("read the remote id of the link: %w", err)
	}
	return remote, nil
}

func (b base) getAuthors(ctx context.Context) (trust.Authors, error) {
	own, err := b.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	stored, err := b.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	return trust.NewAuthors(own.Chain, stored)
}

// ReadShares reads the shares of a vault from their logs: it follows each log from the state cached in
// owned-shares.json to its head.
type ReadShares struct{ base }

// NewReadShares returns the use case over the dependencies.
func NewReadShares(deps Deps) *ReadShares { return &ReadShares{base: base{deps: deps}} }

// Execute returns every share of the vault, closed ones too, whose keys still open what was shared. A vault that is
// not connected, or is received, has none.
func (u *ReadShares) Execute(ctx context.Context, id domain.VaultID) ([]domainshare.Root, error) {
	remote, err := u.getRemote(ctx, id)
	if errors.Is(err, domainshare.ErrNotConnected) || errors.Is(err, domainshare.ErrReceivedVault) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	roots, err := u.ReadRemote(ctx, remote)
	if err != nil {
		return nil, err
	}
	states, err := u.deps.States.ReadShareStates(ctx, id)
	if err != nil {
		return nil, err
	}
	for i := range roots {
		roots[i].Phase = getPhase(states, roots[i].ID)
	}
	return roots, nil
}

// ReadRemote returns every share of the synced vault with the remote id, closed ones too, whose keys still open what was shared. Each is
// in the active phase: the phase is kept by the computer that connects the vault.
func (u *ReadShares) ReadRemote(ctx context.Context, remote []byte) ([]domainshare.Root, error) {
	summaries, err := u.deps.Shares.ListOwnedShares(ctx)
	if err != nil {
		return nil, err
	}
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	cache, err := u.readCache(ctx, own.Chain)
	if err != nil {
		return nil, err
	}
	var roots []domainshare.Root
	for _, summary := range summaries {
		if !bytes.Equal(summary.VaultID, remote) {
			continue
		}
		root, err := u.readRoot(ctx, summary, own, cache)
		if err != nil {
			return nil, err
		}
		roots = append(roots, root)
	}
	if !cache.isChanged {
		return roots, nil
	}
	return roots, u.deps.OwnedShares.WriteOwnedShares(ctx, cache.rows)
}

func getPhase(states []domainshare.Progress, id []byte) domainshare.Phase {
	for _, one := range states {
		if one.ShareRootID == hex.EncodeToString(id) {
			return one.Phase
		}
	}
	return domainshare.PhaseActive
}

func (u *ReadShares) readRoot(ctx context.Context, summary domainshare.Summary, own session.Identity, cache *ownedCache) (domainshare.Root, error) {
	position, isCached := u.readCachedPosition(ctx, cache, summary.ShareRootID)
	if !isCached || position.Version != summary.HeadVersion {
		followed, err := u.follow(ctx, summary.ShareRootID, own.Chain, position, isCached)
		if err != nil {
			return domainshare.Root{}, err
		}
		if err := u.writeCachedPosition(ctx, cache, summary.ShareRootID, followed); err != nil {
			return domainshare.Root{}, err
		}
		position = followed
	}
	if position.Version > summary.HeadVersion {
		// The log moved past the listed head while it was read; the mark of the list belongs to the older head.
		listed, err := u.readSummary(ctx, summary)
		if err != nil {
			return domainshare.Root{}, err
		}
		summary.Rotation = listed.Rotation
	}
	return domainshare.Root{
		ID: summary.ShareRootID, VaultID: summary.VaultID, Folder: position.Folder, Epoch: position.Epoch, Keys: position.Keys,
		Readers: position.Readers, Version: position.Version, HeadID: position.HeadID, IsClosed: summary.IsClosed || position.IsClosed,
		Phase: domainshare.PhaseActive, Rotation: summary.Rotation,
		Account: domainshare.AccountEpochs{Key: position.KeyAccountEpoch, Device: own.KeyEpoch},
	}, nil
}

func (u *ReadShares) follow(
	ctx context.Context, id, ownChain []byte, from domainshare.OwnerPosition, isCached bool,
) (domainshare.OwnerPosition, error) {
	since := uint64(0)
	if isCached {
		since = from.Version - 1
	}
	page, err := u.deps.Shares.GetLog(ctx, id, since)
	if err != nil {
		return domainshare.OwnerPosition{}, err
	}
	entries := page.Entries
	if isCached {
		if entries, err = domainshare.ListEntriesAfter(entries, from.Version, from.HeadID, u.deps.ShareFormat); err != nil {
			return domainshare.OwnerPosition{}, err
		}
	}
	authors, err := trust.NewAuthors(ownChain, page.OwnerChain)
	if err != nil {
		return domainshare.OwnerPosition{}, err
	}
	rules := domainshare.Rules{
		ShareRootID: id, Reader: nil, Authors: authors, Open: u.deps.Crypto.OpenData, Format: u.deps.ShareFormat, LogID: trust.GetShareLogID(id),
	}
	follower := domainshare.NewOwnerFollower(rules, from)
	if err := follower.Follow(ctx, entries); err != nil {
		return domainshare.OwnerPosition{}, err
	}
	if follower.GetPosition().Version == 0 {
		return domainshare.OwnerPosition{}, errNoHead
	}
	return follower.GetPosition(), nil
}

// ownedCache is owned-shares.json as one read of the shares of the account found it, with the rows it changed. A row
// that does not open or read counts as none: the log holds everything it held. So does a row built under another owner
// chain, since a revoke the chain adopted may pin the log of the revoked device past the cached head.
type ownedCache struct {
	rows      []domainshare.OwnedShare
	chainHash [32]byte
	isChanged bool
}

func (u *ReadShares) readCache(ctx context.Context, ownChain []byte) (*ownedCache, error) {
	rows, err := u.deps.OwnedShares.ReadOwnedShares(ctx)
	if err != nil {
		return nil, err
	}
	return &ownedCache{rows: rows, chainHash: sha256.Sum256(ownChain), isChanged: false}, nil
}

func (u *ReadShares) readCachedPosition(ctx context.Context, cache *ownedCache, id []byte) (domainshare.OwnerPosition, bool) {
	key := hex.EncodeToString(id)
	for _, row := range cache.rows {
		if row.ShareRootID != key || !bytes.Equal(row.ChainHash, cache.chainHash[:]) {
			continue
		}
		key, err := u.deps.Crypto.OpenData(ctx, domainshare.GetOwnerStateContext(id), row.Key)
		if err != nil || len(key) != keySize {
			return domainshare.OwnerPosition{}, false
		}
		position, err := domainshare.OpenOwnerPosition([keySize]byte(key), id, row.Sealed)
		if err != nil || position.Version == 0 || position.Version != row.Version || !bytes.Equal(position.HeadID[:], row.HeadID) {
			return domainshare.OwnerPosition{}, false
		}
		return position, true
	}
	return domainshare.OwnerPosition{}, false
}

func (u *ReadShares) writeCachedPosition(ctx context.Context, cache *ownedCache, id []byte, position domainshare.OwnerPosition) error {
	var stateKey [keySize]byte
	if _, err := io.ReadFull(u.deps.Random, stateKey[:]); err != nil {
		return fmt.Errorf("read the key of the state of the share: %w", err)
	}
	sealedKey, err := u.deps.Crypto.SealData(ctx, domainshare.GetOwnerStateContext(id), stateKey[:])
	if err != nil {
		return fmt.Errorf("seal the key of the state of the share: %w", err)
	}
	sealed, err := domainshare.SealOwnerPosition(u.deps.Random, stateKey, id, position)
	if err != nil {
		return fmt.Errorf("seal the state of the share: %w", err)
	}
	key := hex.EncodeToString(id)
	rows := make([]domainshare.OwnedShare, 0, len(cache.rows)+1)
	for _, row := range cache.rows {
		if row.ShareRootID != key {
			rows = append(rows, row)
		}
	}
	rows = append(rows, domainshare.OwnedShare{
		ShareRootID: key, Version: position.Version, HeadID: position.HeadID[:], ChainHash: cache.chainHash[:], Key: sealedKey,
		Sealed: sealed,
	})
	cache.rows = rows
	cache.isChanged = true
	return nil
}

func (b base) getRoot(ctx context.Context, at ref) (domainshare.Root, error) {
	if _, err := b.getRemote(ctx, at.vault); err != nil {
		return domainshare.Root{}, err
	}
	roots, err := NewReadShares(b.deps).Execute(ctx, at.vault)
	if err != nil {
		return domainshare.Root{}, err
	}
	root, isFound := domainshare.FindRoot(roots, at.folder)
	if !isFound {
		return domainshare.Root{}, at.missing
	}
	return root, nil
}

// draft is an entry of the share log before its place in the log, its bodies and its signature are set: the key of
// its epoch, the folder it names the share by, the change its owner body records and the seals that go beside it. A rotation
// carries the count of reader revokes its seals were made after, and whether every reader got its current box.
type draft struct {
	kind            domainshare.LogKind
	subject         []byte
	vaultID         []byte
	epoch           uint32
	key             [32]byte
	folder          string
	body            domainshare.OwnerBody
	seals           []*domainshare.MemberSeal
	previous        []byte
	readerRevokes   uint64
	hasCurrentBoxes bool
}

func (b base) sign(ctx context.Context, vault domain.VaultID, id []byte, version uint64, prev [32]byte, d draft) (*domainshare.LogEntry, error) {
	author, err := b.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if len(d.body.Key) > 0 {
		// Read before the body is sealed: the epoch of the keys that seal it is this one or a later one, never an earlier one.
		d.body.AccountEpoch = author.KeyEpoch
	}
	d.body.At = b.deps.Clock.Now().UTC()
	owner, err := d.body.Encode()
	if err != nil {
		return nil, err
	}
	sealedOwner, err := b.deps.Crypto.SealData(ctx, domainshare.GetOwnerBodyContext(id, version), owner)
	if err != nil {
		return nil, fmt.Errorf("seal the owner body: %w", err)
	}
	name, err := b.getShareName(ctx, vault, d.folder)
	if err != nil {
		return nil, err
	}
	sealedShare, err := domainshare.SealBody(b.deps.Random, d.key, id, d.epoch, name)
	if err != nil {
		return nil, err
	}
	entry := &domainshare.LogEntry{
		ShareRootID: id, Version: version, Kind: d.kind, VaultID: d.vaultID, Epoch: d.epoch, SubjectKey: d.subject,
		OwnerBody: sealedOwner, ShareBody: sealedShare, PrevKeySeal: d.previous, KeyCommitment: nil, AuthorKey: author.DeviceSignKey,
		PrevHash: nil, Signature: nil,
	}
	if d.kind == domainshare.LogCreate || d.kind == domainshare.LogRemoveReader || d.kind == domainshare.LogRotate {
		commitment := domainshare.GetKeyCommitment(d.key, id, d.epoch)
		entry.KeyCommitment = commitment[:]
	}
	if version > 1 {
		entry.PrevHash = prev[:]
	}
	if entry.Signature, err = b.deps.Identity.SignAsDevice(ctx, b.deps.ShareFormat.GetEntryMessage(entry)); err != nil {
		return nil, err
	}
	return entry, nil
}

func (b base) appendEntry(ctx context.Context, entry *domainshare.LogEntry, seals []*domainshare.MemberSeal, readerRevokes uint64) error {
	isCommitted, err := b.deps.Shares.AppendLogEntry(ctx, entry, seals, readerRevokes)
	if errors.Is(err, domainshare.ErrReaderNotAdded) {
		return domainshare.ErrReaderNotAdded
	}
	if err != nil {
		return err
	}
	if !isCommitted {
		return errMoved
	}
	return nil
}

func (b base) change(ctx context.Context, at ref, build func(root domainshare.Root) (draft, error)) (domainshare.Root, error) {
	hasRotated := false
	for range maxTries {
		tried, err := b.changeOnce(ctx, at, build, !hasRotated)
		if err != nil {
			return domainshare.Root{}, err
		}
		if tried.isDone {
			return tried.root, nil
		}
		hasRotated = hasRotated || tried.isRotated
	}
	return domainshare.Root{}, domainshare.ErrLogBusy
}

// attempt is one try of change: isRotated says it appended a rotation before the entry, isDone that it appended the entry.
type attempt struct {
	root      domainshare.Root
	isDone    bool
	isRotated bool
}

func (b base) changeOnce(ctx context.Context, at ref, build func(root domainshare.Root) (draft, error), mayRotate bool) (attempt, error) {
	root, err := b.getRoot(ctx, at)
	if err != nil {
		return attempt{}, err
	}
	d, err := build(root)
	if err != nil {
		return attempt{}, err
	}
	// A change rotates first at most once: a rotation sealed to an old box leaves the share marked, and the entry waits for no second one.
	isRotatingFirst := mayRotate && root.IsRotationDue() && !isRekeyOrClose(d.kind)
	if isRotatingFirst {
		if d, err = b.newRotation(ctx, root, nil); err != nil {
			return attempt{}, err
		}
	}
	err = b.commit(ctx, at.vault, root, d)
	if errors.Is(err, errMoved) {
		return attempt{root: root, isDone: false, isRotated: false}, nil
	}
	return attempt{root: root, isDone: err == nil && !isRotatingFirst, isRotated: err == nil && isRotatingFirst}, err
}

func (b base) commit(ctx context.Context, vault domain.VaultID, root domainshare.Root, d draft) error {
	entry, err := b.sign(ctx, vault, root.ID, root.Version+1, root.HeadID, d)
	if err != nil {
		return err
	}
	return b.appendEntry(ctx, entry, d.seals, d.readerRevokes)
}

func isRekeyOrClose(kind domainshare.LogKind) bool {
	return kind == domainshare.LogRotate || kind == domainshare.LogRemoveReader || kind == domainshare.LogClose
}

func (b base) setPhase(ctx context.Context, id domain.VaultID, shareID []byte, phase domainshare.Phase) error {
	states, err := b.deps.States.ReadShareStates(ctx, id)
	if err != nil {
		return err
	}
	key := hex.EncodeToString(shareID)
	kept := make([]domainshare.Progress, 0, len(states)+1)
	for _, one := range states {
		if one.ShareRootID != key {
			kept = append(kept, one)
		}
	}
	return b.deps.States.WriteShareStates(ctx, id, append(kept, domainshare.Progress{ShareRootID: key, Phase: phase}))
}

func (b base) dropPhase(ctx context.Context, id domain.VaultID, shareID []byte) error {
	states, err := b.deps.States.ReadShareStates(ctx, id)
	if err != nil {
		return err
	}
	key := hex.EncodeToString(shareID)
	kept := make([]domainshare.Progress, 0, len(states))
	for _, one := range states {
		if one.ShareRootID != key {
			kept = append(kept, one)
		}
	}
	return b.deps.States.WriteShareStates(ctx, id, kept)
}

// Overview is the sharing of one folder as the owner lists it.
type Overview struct {
	State   string
	Readers []domainshare.Reader
}

// GetShare reads the sharing of a folder.
type GetShare struct{ base }

// NewGetShare returns the use case over the dependencies.
func NewGetShare(deps Deps) *GetShare { return &GetShare{base: base{deps: deps}} }

// Execute returns the state of the folder and its readers, the removed ones too.
func (u *GetShare) Execute(ctx context.Context, id domain.VaultID, folder string) (Overview, error) {
	root, err := u.getRoot(ctx, ref{vault: id, folder: folder, missing: domainshare.ErrNotShared})
	if errors.Is(err, domainshare.ErrNotShared) {
		return Overview{State: domainshare.StateNotShared, Readers: nil}, nil
	}
	if err != nil {
		return Overview{}, err
	}
	return Overview{State: root.GetState(), Readers: root.Readers}, nil
}

func (b base) getShareName(ctx context.Context, id domain.VaultID, folder string) (domainshare.Body, error) {
	if domainshare.NormalizeFolder(folder) != "" {
		return domainshare.Body{Name: domainshare.GetShareName(folder)}, nil
	}
	link, err := b.deps.Links.ReadLink(ctx, id)
	if err != nil {
		return domainshare.Body{}, err
	}
	return domainshare.Body{Name: link.CatalogName}, nil
}
