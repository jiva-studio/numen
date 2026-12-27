// Package endorse makes the revisions that a device about to be revoked wrote count after the revoke: a device that stays signs a new
// revision over each head the revoked device authored, with the same file, so every head of the account has an author that is
// trusted. What the revoked device writes later has no endorsement and no device trusts it.
package endorse

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	maxRounds = 3
	keySize   = 32
)

// ErrNotEndorsed means heads of the revoked devices were still there after the last round, because other devices wrote to the same files
// again and again.
var ErrNotEndorsed = errors.New("the files of the devices to revoke changed while they were endorsed")

var errNoConflict = errors.New("the server refused the endorsements and named no file")

var errUnknownConflict = errors.New("the server refused the endorsements and named none of the files it was sent")

var errNoKey = errors.New("the vault has no key for the epoch of a head")

// Shares reads the shares of a synced vault.
type Shares interface {
	ReadRemote(ctx context.Context, remote []byte) ([]domainshare.Root, error)
}

// Rotation gives a synced vault a key of the epoch of the account keys and returns the keys of the vault.
type Rotation interface {
	RotateRemote(ctx context.Context, remote []byte) ([]vaultlink.VaultKey, error)
}

// Deps are what the use case needs.
type Deps struct {
	Identity      ports.Identity
	Catalog       ports.CatalogAccess
	CatalogFormat vaultlink.CatalogFormat
	Bodies        ports.CatalogBodies
	Chain         ports.Chain
	Crypto        ports.Crypto
	Shares        Shares
	Rotation      Rotation
	Revisions     ports.RevisionHistory
	Format        note.RevisionFormat
	Metas         ports.Metas
	Random        io.Reader
}

// Endorse signs the heads of the revoked devices.
type Endorse struct{ deps Deps }

// NewEndorse returns the use case over the dependencies.
func NewEndorse(deps Deps) *Endorse { return &Endorse{deps: deps} }

// vault is a synced vault of the catalog with its keys by epoch, its shares by id and the epoch of the account keys.
type vault struct {
	remote   []byte
	keys     []vaultlink.VaultKey
	roots    map[string]domainshare.Root
	keyEpoch uint32
}

// Execute signs, in every vault of the catalog, a revision over each head whose valid author is one of the revoked devices. The revision
// carries the metadata under the newest key of the vault, or under the current key of the share of the file. A vault whose newest key is
// older than the account keys gets a new key first, as the server refuses a revision under an older one. A head that does not
// verify, a head of another author and a file of a closed share are left as they are, and so is a vault the server no longer has.
func (u *Endorse) Execute(ctx context.Context, revoked [][]byte) error {
	if len(revoked) == 0 {
		return nil
	}
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	vaults, err := u.readVaults(ctx, own)
	if err != nil {
		return err
	}
	for _, one := range vaults {
		err := u.signVault(ctx, one, own.DeviceSignKey, revoked)
		if errors.Is(err, vaultlink.ErrNoVault) {
			continue
		}
		if err != nil {
			return fmt.Errorf("endorse the vault %x: %w", one.remote, err)
		}
	}
	return nil
}

func (u *Endorse) readVaults(ctx context.Context, own session.Identity) ([]vault, error) {
	stored, err := u.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return nil, err
	}
	authors, err := trust.NewAuthors(own.Chain, stored)
	if err != nil {
		return nil, err
	}
	entries, err := u.deps.Catalog.GetEntries(ctx)
	if err != nil {
		return nil, err
	}
	if err := vaultlink.CheckCatalog(entries, authors, u.deps.CatalogFormat, trust.GetCatalogLogID()); err != nil {
		return nil, err
	}
	var vaults []vault
	for _, last := range getLastEntries(entries) {
		body, err := u.openBody(ctx, last)
		if err != nil {
			return nil, err
		}
		if !body.Removed {
			vaults = append(vaults, vault{remote: last.VaultID, keys: body.GetKeys(), roots: nil, keyEpoch: own.KeyEpoch})
		}
	}
	return vaults, nil
}

func getLastEntries(entries []*vaultlink.CatalogEntry) []*vaultlink.CatalogEntry {
	var last []*vaultlink.CatalogEntry
	positions := map[string]int{}
	for _, entry := range entries {
		at, isKnown := positions[string(entry.VaultID)]
		if !isKnown {
			positions[string(entry.VaultID)] = len(last)
			last = append(last, entry)
			continue
		}
		last[at] = entry
	}
	return last
}

func (u *Endorse) openBody(ctx context.Context, entry *vaultlink.CatalogEntry) (vaultlink.CatalogBody, error) {
	plain, err := u.deps.Crypto.OpenData(ctx, vaultlink.GetCatalogContext(entry.VaultID, entry.Version), entry.EncryptedBody)
	if err != nil {
		return vaultlink.CatalogBody{}, fmt.Errorf("open the body of catalog entry %d: %w", entry.Version, err)
	}
	return u.deps.Bodies.ParseCatalogBody(plain)
}

func (u *Endorse) signVault(ctx context.Context, target vault, own []byte, revoked [][]byte) error {
	roots, err := u.deps.Shares.ReadRemote(ctx, target.remote)
	if err != nil {
		return err
	}
	target.roots = map[string]domainshare.Root{}
	for _, root := range roots {
		target.roots[string(root.ID)] = root
	}
	return u.confirmVault(ctx, target, own, revoked)
}

func (u *Endorse) confirmVault(ctx context.Context, target vault, own []byte, revoked [][]byte) error {
	for range maxRounds {
		stored, err := u.listHeads(ctx, target, revoked)
		if err != nil || len(stored) == 0 {
			return err
		}
		if target.keys, err = u.readCurrentKeys(ctx, target); err != nil {
			return err
		}
		for start := 0; start < len(stored); start += note.BatchFiles {
			if err := u.commit(ctx, target, own, stored[start:min(start+note.BatchFiles, len(stored))]); err != nil {
				return err
			}
		}
	}
	left, err := u.listHeads(ctx, target, revoked)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		return ErrNotEndorsed
	}
	return nil
}

func (u *Endorse) readCurrentKeys(ctx context.Context, target vault) ([]vaultlink.VaultKey, error) {
	if vaultlink.GetNewestEpoch(target.keys) >= target.keyEpoch {
		return target.keys, nil
	}
	return u.deps.Rotation.RotateRemote(ctx, target.remote)
}

func (u *Endorse) listHeads(ctx context.Context, target vault, revoked [][]byte) ([]*note.StoredRevision, error) {
	isRevoked := func(sign []byte) bool {
		return slices.ContainsFunc(revoked, func(key []byte) bool { return bytes.Equal(key, sign) })
	}
	var found []*note.StoredRevision
	var since uint64
	for pages := 1; ; pages++ {
		page, err := u.deps.Revisions.GetPage(ctx, target.remote, since, 0)
		if err != nil {
			return nil, err
		}
		for _, stored := range page.Changes {
			if note.CheckStoredRevision(stored, target.remote, isRevoked, u.deps.Format) == nil && target.isOpen(stored.Revision) {
				found = append(found, stored)
			}
		}
		if err := u.deps.Format.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return nil, err
		}
		since = page.NextSeq
		if !page.HasMore {
			return found, nil
		}
	}
}

func (v vault) isOpen(revision *note.Revision) bool {
	// The server refuses every revision of a file in a closed share, so its head stays as it is.
	if len(revision.ShareRootID) == 0 {
		return true
	}
	root, isKnown := v.roots[string(revision.ShareRootID)]
	return isKnown && !root.IsClosed
}

func (u *Endorse) commit(ctx context.Context, target vault, own []byte, heads []*note.StoredRevision) error {
	revisions := make([]*note.Revision, 0, len(heads))
	for _, head := range heads {
		revision, err := u.sign(ctx, target, own, head)
		if err != nil {
			return err
		}
		revisions = append(revisions, revision)
	}
	for len(revisions) > 0 {
		response, err := u.deps.Revisions.Commit(ctx, target.remote, revisions)
		if err != nil {
			return err
		}
		if response.IsCommitted {
			return nil
		}
		if len(response.Conflicts) == 0 {
			return errNoConflict
		}
		rest := withoutConflicts(revisions, response.Conflicts)
		if len(rest) == len(revisions) {
			return errUnknownConflict
		}
		revisions = rest
	}
	return nil
}

func (u *Endorse) sign(ctx context.Context, target vault, own []byte, head *note.StoredRevision) (*note.Revision, error) {
	old := head.Revision
	meta, epoch, err := u.sealMeta(target, old)
	if err != nil {
		return nil, err
	}
	revision := &note.Revision{
		VaultID: old.VaultID, FileID: old.FileID, ParentID: head.ID, BlobID: old.BlobID, BlobHash: old.BlobHash,
		BlobSize: old.BlobSize, EncryptedMeta: meta, PathHash: old.PathHash, ShareRootID: old.ShareRootID,
		IsDeleted: old.IsDeleted, Epoch: epoch, AuthorKey: own, FileVersion: old.FileVersion + 1, Signature: nil,
	}
	signature, err := u.deps.Identity.SignAsDevice(ctx, u.deps.Format.GetRevisionMessage(revision))
	if err != nil {
		return nil, err
	}
	revision.Signature = signature
	return revision, nil
}

func (u *Endorse) sealMeta(target vault, old *note.Revision) ([]byte, uint32, error) {
	// The server refuses a file outside every share below the highest epoch of the vault, and a share file at another epoch than its share.
	if len(old.ShareRootID) > 0 {
		return u.sealSharedMeta(target.roots[string(old.ShareRootID)], old)
	}
	newest := vaultlink.GetNewestEpoch(target.keys)
	if old.Epoch >= newest {
		return old.EncryptedMeta, old.Epoch, nil
	}
	if len(old.EncryptedMeta) == 0 {
		return nil, newest, nil
	}
	key, isKnown := getVaultKey(target.keys, old.Epoch)
	newestKey, isNewestKnown := getVaultKey(target.keys, newest)
	if !isKnown || !isNewestKnown {
		return nil, 0, fmt.Errorf("%w: epoch %d or %d", errNoKey, old.Epoch, newest)
	}
	meta, err := u.deps.Metas.OpenVaultMeta(key, old.VaultID, old.FileID, old.EncryptedMeta)
	if err != nil {
		return nil, 0, fmt.Errorf("open the metadata of a head: %w", err)
	}
	sealed, err := u.deps.Metas.SealVaultMeta(u.deps.Random, newestKey, old.VaultID, old.FileID, meta)
	if err != nil {
		return nil, 0, err
	}
	return sealed, newest, nil
}

func (u *Endorse) sealSharedMeta(root domainshare.Root, old *note.Revision) ([]byte, uint32, error) {
	if old.Epoch == root.Epoch {
		return old.EncryptedMeta, old.Epoch, nil
	}
	if len(old.EncryptedMeta) == 0 {
		return nil, root.Epoch, nil
	}
	key, isKnown := root.Keys.Get(old.Epoch)
	current, isCurrentKnown := root.GetKey()
	if !isKnown || !isCurrentKnown {
		return nil, 0, fmt.Errorf("%w: epoch %d or %d of a share", errNoKey, old.Epoch, root.Epoch)
	}
	meta, err := u.deps.Metas.OpenShareMeta(key, root.ID, old.FileID, old.Epoch, old.EncryptedMeta)
	if err != nil {
		return nil, 0, fmt.Errorf("open the metadata of a head of a share: %w", err)
	}
	sealed, err := u.deps.Metas.SealShareMeta(u.deps.Random, current, root.ID, old.FileID, root.Epoch, meta)
	if err != nil {
		return nil, 0, err
	}
	return sealed, root.Epoch, nil
}

func getVaultKey(keys []vaultlink.VaultKey, epoch uint32) ([32]byte, bool) {
	at := slices.IndexFunc(keys, func(one vaultlink.VaultKey) bool { return one.Epoch == epoch && len(one.Key) == keySize })
	if at < 0 {
		return [32]byte{}, false
	}
	return [32]byte(keys[at].Key), true
}

func withoutConflicts(revisions []*note.Revision, conflicts []note.RevisionConflict) []*note.Revision {
	var rest []*note.Revision
	for _, revision := range revisions {
		isConflict := false
		for _, conflict := range conflicts {
			isConflict = isConflict || bytes.Equal(conflict.FileID, revision.FileID)
		}
		if !isConflict {
			rest = append(rest, revision)
		}
	}
	return rest
}
