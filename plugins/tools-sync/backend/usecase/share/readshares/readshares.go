// Package readshares reads the shares the account owns from their logs.
package readshares

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const keySize = 32

var errNoHead = errors.New("the share log has no entry at its head")

// Deps are what reading the shares of the account needs.
type Deps struct {
	Shares      ports.ShareOwner
	OwnedShares ports.OwnedShares
	ShareFormat domainshare.LogFormat
	Crypto      ports.Crypto
	Identity    ports.Identity
	Links       ports.Links
	States      ports.ShareStates
	Positions   ports.OwnerPositions
	Codec       domainshare.LogCodec
	Random      io.Reader
}

// ReadShares reads the shares of a vault from their logs: it follows each log from the state cached in
// owned-shares.json to its head.
type ReadShares struct{ deps Deps }

// NewReadShares returns the use case over the dependencies.
func NewReadShares(deps Deps) *ReadShares { return &ReadShares{deps: deps} }

// GetRemote returns the remote id of a vault the account syncs. A vault that is not connected is ErrNotConnected, a
// received one ErrReceivedVault.
func (u *ReadShares) GetRemote(ctx context.Context, id domain.VaultID) ([]byte, error) {
	link, err := u.deps.Links.ReadLink(ctx, id)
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

// Execute returns every share of the vault, closed ones too, whose keys still open what was shared. A vault that is
// not connected, or is received, has none.
func (u *ReadShares) Execute(ctx context.Context, id domain.VaultID) ([]domainshare.Root, error) {
	remote, err := u.GetRemote(ctx, id)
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

// GetRoot returns the share of the folder of a vault the account syncs; missing is what it answers for a folder that
// is not shared.
func (u *ReadShares) GetRoot(ctx context.Context, id domain.VaultID, folder string, missing error) (domainshare.Root, error) {
	if _, err := u.GetRemote(ctx, id); err != nil {
		return domainshare.Root{}, err
	}
	roots, err := u.Execute(ctx, id)
	if err != nil {
		return domainshare.Root{}, err
	}
	root, isFound := domainshare.FindRoot(roots, folder)
	if !isFound {
		return domainshare.Root{}, missing
	}
	return root, nil
}

// ReadRemote returns every share of the synced vault with the remote id, closed ones too, whose keys still open what was shared. Each is
// in the active phase: the phase is kept by the computer that connects the vault.
func (u *ReadShares) ReadRemote(ctx context.Context, remote []byte) ([]domainshare.Root, error) {
	byRemote, err := u.readRemotes(ctx, [][]byte{remote})
	return byRemote[hex.EncodeToString(remote)], err
}

// ReadVaults returns the shares of each vault of ids as Execute does, asking the server for the shares of the account
// once. A vault that is not connected, or is received, is left out.
func (u *ReadShares) ReadVaults(ctx context.Context, ids []domain.VaultID) (map[domain.VaultID][]domainshare.Root, error) {
	remotes := map[domain.VaultID][]byte{}
	for _, id := range ids {
		remote, err := u.GetRemote(ctx, id)
		if errors.Is(err, domainshare.ErrNotConnected) || errors.Is(err, domainshare.ErrReceivedVault) {
			continue
		}
		if err != nil {
			return nil, err
		}
		remotes[id] = remote
	}
	if len(remotes) == 0 {
		return map[domain.VaultID][]domainshare.Root{}, nil
	}
	byRemote, err := u.readRemotes(ctx, slices.Collect(maps.Values(remotes)))
	if err != nil {
		return nil, err
	}
	read := map[domain.VaultID][]domainshare.Root{}
	for id, remote := range remotes {
		roots := slices.Clone(byRemote[hex.EncodeToString(remote)])
		states, err := u.deps.States.ReadShareStates(ctx, id)
		if err != nil {
			return nil, err
		}
		for i := range roots {
			roots[i].Phase = getPhase(states, roots[i].ID)
		}
		read[id] = roots
	}
	return read, nil
}

func (u *ReadShares) readRemotes(ctx context.Context, remotes [][]byte) (map[string][]domainshare.Root, error) {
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
	roots := map[string][]domainshare.Root{}
	for _, summary := range summaries {
		if !slices.ContainsFunc(remotes, func(remote []byte) bool { return bytes.Equal(summary.VaultID, remote) }) {
			continue
		}
		root, err := u.readRoot(ctx, summary, own, cache)
		if err != nil {
			return nil, err
		}
		key := hex.EncodeToString(summary.VaultID)
		roots[key] = append(roots[key], root)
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
		Phase: domainshare.PhaseActive, Rotation: summary.Rotation, Account: domainshare.AccountEpochs{Key: position.KeyAccountEpoch, Device: own.KeyEpoch},
	}, nil
}

func (u *ReadShares) readSummary(ctx context.Context, old domainshare.Summary) (domainshare.Summary, error) {
	summaries, err := u.deps.Shares.ListOwnedShares(ctx)
	if err != nil {
		return domainshare.Summary{}, err
	}
	for _, summary := range summaries {
		if bytes.Equal(summary.ShareRootID, old.ShareRootID) {
			return summary, nil
		}
	}
	return old, nil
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
		ShareRootID: id, Reader: nil, Authors: authors, Open: u.deps.Crypto.OpenData, Codec: u.deps.Codec, Format: u.deps.ShareFormat, LogID: trust.GetShareLogID(id),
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
		position, err := u.deps.Positions.OpenOwnerPosition([keySize]byte(key), id, row.Sealed)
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
	sealed, err := u.deps.Positions.SealOwnerPosition(u.deps.Random, stateKey, id, position)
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
