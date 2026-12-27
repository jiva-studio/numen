// Package rotatevaultkeys gives every connected vault a key of the epoch of the account keys.
package rotatevaultkeys

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	maxTries = 3
	keySize  = 32
)

// ErrInvalidCatalog means the catalog of the server is not a signed, unbroken log of the devices of the account.
var ErrInvalidCatalog = vaultlink.ErrInvalidCatalog

// ErrOlderKey means the newest key of a catalog entry is of an earlier epoch than the key the device stored.
var ErrOlderKey = errors.New("the catalog offers a vault key older than the stored one")

// ErrCatalogBusy means other devices appended to the catalog first, every time.
var ErrCatalogBusy = errors.New("the catalog changed on another device again and again")

// Deps are what the use case needs.
type Deps struct {
	Catalog  ports.CatalogAccess
	Format   vaultlink.CatalogFormat
	Bodies   ports.CatalogBodies
	Chain    ports.Chain
	Crypto   ports.Crypto
	Identity ports.Identity
	Host     ports.Host
	State    ports.Links
	Random   io.Reader
}

// RotateVaultKeys appends the catalog entries that carry a new vault key for the epoch of the account.
type RotateVaultKeys struct{ deps Deps }

// NewRotateVaultKeys returns the use case over the dependencies.
func NewRotateVaultKeys(deps Deps) *RotateVaultKeys { return &RotateVaultKeys{deps: deps} }

// Execute returns the number of vaults it gave a new key. A vault whose newest key has the epoch of the account keys, or a later
// one, is left alone, so the device that loses the race of the catalog finds the entry of the winner and makes no second key. A received
// share is left alone too, as only its owner rotates its key.
func (u *RotateVaultKeys) Execute(ctx context.Context) (int, error) {
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil || own.KeyEpoch == 0 || own.IsRevoked {
		return 0, err
	}
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return 0, err
	}
	rotated := 0
	for _, vault := range vaults {
		isRotated, err := u.rotate(ctx, vault.ID, own)
		if err != nil {
			return rotated, err
		}
		if isRotated {
			rotated++
		}
	}
	return rotated, nil
}

// RotateVault gives the vault a key of the epoch of the account keys when the chain of the server is at a later epoch than
// the newest key of the vault and the device holds the keys of that epoch. It reports whether the newest key of the vault
// changed and whether it is still of an earlier epoch than the chain. A vault that is not connected and a received share,
// which only its owner rotates, are never pending.
func (u *RotateVaultKeys) RotateVault(ctx context.Context, id domain.VaultID) (ports.VaultKeyState, error) {
	unchanged := ports.VaultKeyState{IsChanged: false, IsPending: false}
	target, err := u.readTarget(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return unchanged, nil
	}
	if err != nil || target.link.Kind == vaultlink.KindReceived {
		return unchanged, err
	}
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return unchanged, err
	}
	epoch, err := u.readChainEpoch(ctx, own)
	before := target.link.GetNewestKeyEpoch()
	if err != nil || before >= epoch {
		return unchanged, err
	}
	if own.KeyEpoch > before && !own.IsRevoked {
		if _, err := u.rotate(ctx, id, own); err != nil {
			return unchanged, err
		}
	}
	link, err := u.deps.State.ReadLink(ctx, id)
	if err != nil {
		return unchanged, err
	}
	after := link.GetNewestKeyEpoch()
	return ports.VaultKeyState{IsChanged: after > before, IsPending: after < epoch}, nil
}

func (u *RotateVaultKeys) readChainEpoch(ctx context.Context, own session.Identity) (uint32, error) {
	stored, err := u.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return 0, err
	}
	authors, err := trust.NewAuthors(own.Chain, stored)
	if err != nil {
		return 0, err
	}
	return authors.GetKeyEpoch(), nil
}

func (u *RotateVaultKeys) rotate(ctx context.Context, id domain.VaultID, own session.Identity) (bool, error) {
	target, err := u.readTarget(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if target.link.Kind == vaultlink.KindReceived || isRotatedFor(target.link, own) {
		return false, nil
	}
	for range maxTries {
		isRotated, isDone, err := u.tryRotate(ctx, &target, own)
		if err != nil || isDone {
			return isRotated, err
		}
	}
	return false, ErrCatalogBusy
}

func (u *RotateVaultKeys) readTarget(ctx context.Context, id domain.VaultID) (connectedVault, error) {
	link, err := u.deps.State.ReadLink(ctx, id)
	if err != nil {
		return connectedVault{}, err
	}
	remote, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return connectedVault{}, fmt.Errorf("read the remote id of the link: %w", err)
	}
	return connectedVault{id: id, remote: remote, link: link}, nil
}

// RotateRemote gives the synced vault of the catalog a key of the epoch of the account keys, also when no vault of this device
// is connected to it, and returns the keys of the vault. It returns vaultlink.ErrNoVault for a vault the catalog does not have
// or lists as removed.
func (u *RotateVaultKeys) RotateRemote(ctx context.Context, remote []byte) ([]vaultlink.VaultKey, error) {
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	for range maxTries {
		stored, err := u.readStored(ctx, remote, own)
		if err != nil {
			return nil, err
		}
		if stored == nil {
			return nil, vaultlink.ErrNoVault
		}
		if stored.hasKeyFor(own) {
			return stored.body.GetKeys(), nil
		}
		keys, err := u.appendFreshKey(ctx, stored, own)
		if err != nil || keys != nil {
			return keys, err
		}
	}
	return nil, ErrCatalogBusy
}

// storedVault is a vault of the catalog as its last entry describes it, with the entries it was read from.
type storedVault struct {
	id      []byte
	body    vaultlink.CatalogBody
	entries []*vaultlink.CatalogEntry
}

func (s *storedVault) hasKeyFor(own session.Identity) bool {
	return vaultlink.GetNewestEpoch(s.body.GetKeys()) >= own.KeyEpoch
}

func (u *RotateVaultKeys) readStored(ctx context.Context, remote []byte, own session.Identity) (*storedVault, error) {
	entries, err := u.readEntries(ctx, own)
	if err != nil {
		return nil, err
	}
	last := getLastEntry(entries, remote)
	if last == nil {
		return nil, nil
	}
	body, err := u.openBody(ctx, last)
	if err != nil || body.Removed {
		return nil, err
	}
	return &storedVault{id: last.VaultID, body: body, entries: entries}, nil
}

func (u *RotateVaultKeys) appendFreshKey(ctx context.Context, stored *storedVault, own session.Identity) ([]vaultlink.VaultKey, error) {
	next, err := addFreshKey(u.deps.Random, stored.body.GetKeys(), own.KeyEpoch)
	if err != nil {
		return nil, err
	}
	return u.append(ctx, stored.entries, stored.id, withKeys(stored.body, next), own)
}

func (u *RotateVaultKeys) tryRotate(ctx context.Context, target *connectedVault, own session.Identity) (isRotated, isDone bool, err error) {
	stored, err := u.readStored(ctx, target.remote, own)
	if err != nil || stored == nil {
		return false, true, err
	}
	if err := u.store(ctx, target, stored.body.GetKeys()); err != nil {
		return false, true, err
	}
	if stored.hasKeyFor(own) {
		return false, true, nil
	}
	keys, err := u.appendFreshKey(ctx, stored, own)
	if err != nil {
		return false, true, err
	}
	if keys == nil {
		return false, false, nil
	}
	return true, true, u.store(ctx, target, keys)
}

func (u *RotateVaultKeys) readEntries(ctx context.Context, own session.Identity) ([]*vaultlink.CatalogEntry, error) {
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
	if err := vaultlink.CheckCatalog(entries, authors, u.deps.Format, trust.GetCatalogLogID()); err != nil {
		return nil, err
	}
	return entries, nil
}

// connectedVault is a connected vault with the link it keeps.
type connectedVault struct {
	id     domain.VaultID
	remote []byte
	link   vaultlink.Link
}

func (u *RotateVaultKeys) store(ctx context.Context, target *connectedVault, keys []vaultlink.VaultKey) error {
	known := target.link.GetNewestKeyEpoch()
	newest := vaultlink.GetNewestEpoch(keys)
	if newest < known {
		return fmt.Errorf("%w: epoch %d, stored %d", ErrOlderKey, newest, known)
	}
	if newest == known {
		return nil
	}
	first, later, err := vaultlink.SealKeys(ctx, u.deps.Crypto, target.remote, keys)
	if err != nil {
		return err
	}
	target.link.SealedKey, target.link.LaterKeys = first, later
	return u.deps.State.UpdateLink(ctx, target.id, func(fresh *vaultlink.Link) error {
		fresh.SealedKey, fresh.LaterKeys = first, later
		return nil
	})
}

func addFreshKey(random io.Reader, keys []vaultlink.VaultKey, epoch uint32) ([]vaultlink.VaultKey, error) {
	fresh := make([]byte, keySize)
	if _, err := io.ReadFull(random, fresh); err != nil {
		return nil, fmt.Errorf("make a vault key: %w", err)
	}
	return append(append([]vaultlink.VaultKey(nil), keys...), vaultlink.VaultKey{Epoch: epoch, Key: fresh}), nil
}

func withKeys(body vaultlink.CatalogBody, keys []vaultlink.VaultKey) vaultlink.CatalogBody {
	return vaultlink.CatalogBody{LocalID: body.LocalID, Name: body.Name, Key: body.Key, Keys: keys, Removed: false}
}

func getLastEntry(entries []*vaultlink.CatalogEntry, vaultID []byte) *vaultlink.CatalogEntry {
	for _, entry := range slices.Backward(entries) {
		if bytes.Equal(entry.VaultID, vaultID) {
			return entry
		}
	}
	return nil
}

func (u *RotateVaultKeys) openBody(ctx context.Context, entry *vaultlink.CatalogEntry) (vaultlink.CatalogBody, error) {
	plain, err := u.deps.Crypto.OpenData(ctx, vaultlink.GetCatalogContext(entry.VaultID, entry.Version), entry.EncryptedBody)
	if err != nil {
		return vaultlink.CatalogBody{}, fmt.Errorf("open the body of catalog entry %d: %w", entry.Version, err)
	}
	return u.deps.Bodies.ParseCatalogBody(plain)
}

func (u *RotateVaultKeys) append(ctx context.Context, entries []*vaultlink.CatalogEntry, vaultID []byte, next vaultlink.CatalogBody, own session.Identity) ([]vaultlink.VaultKey, error) {
	entry, err := u.newEntry(ctx, entries, vaultID, next, own)
	if err != nil {
		return nil, err
	}
	isCommitted, err := u.deps.Catalog.AppendEntry(ctx, entry)
	if err != nil {
		return nil, err
	}
	if !isCommitted {
		return nil, nil
	}
	return next.Keys, nil
}

func (u *RotateVaultKeys) newEntry(ctx context.Context, entries []*vaultlink.CatalogEntry, vaultID []byte, body vaultlink.CatalogBody, own session.Identity) (*vaultlink.CatalogEntry, error) {
	entry := &vaultlink.CatalogEntry{
		Version: uint64(len(entries)) + 1, VaultID: vaultID, IsCreatingVault: false, AuthorKey: own.DeviceSignKey,
		PrevHash: nil, Signature: nil, EncryptedBody: nil, StoredBytes: nil,
	}
	if len(entries) > 0 {
		previous := u.deps.Format.GetEntryID(entries[len(entries)-1])
		entry.PrevHash = previous[:]
	}
	plain, err := u.deps.Bodies.EncodeCatalogBody(body)
	if err != nil {
		return nil, err
	}
	if entry.EncryptedBody, err = u.deps.Crypto.SealData(ctx, vaultlink.GetCatalogContext(vaultID, entry.Version), plain); err != nil {
		return nil, fmt.Errorf("seal the body of a catalog entry: %w", err)
	}
	if entry.Signature, err = u.deps.Identity.SignAsDevice(ctx, u.deps.Format.GetEntryMessage(entry)); err != nil {
		return nil, err
	}
	return entry, nil
}

const (
	roundInterval = time.Minute
	longestWait   = 5 * time.Minute
	maxDetail     = 500
	failedKey     = "rotate-vault-keys-failed"
	failedText    = "Could not give a vault its new key"
)

// LoopDeps are what the loop needs besides the use case.
type LoopDeps struct {
	Deps

	Health  ports.Health
	Jitter  ports.Jitter
	SignIns ports.SignIns
}

// Waker asks the sync loop for a pass over every vault.
type Waker interface {
	WakeAll()
}

// rotation gives each vault the key of the newest epoch.
type rotation interface {
	Execute(ctx context.Context) (int, error)
}

// Loop gives the vaults the keys of a new epoch as soon as the device holds the account keys of it, and again at each round.
type Loop struct {
	rotate   rotation
	clock    ports.Clock
	jitter   ports.Jitter
	signIns  ports.SignIns
	health   ports.Health
	waker    Waker
	isFailed bool
	isClean  bool
}

// NewLoop returns the loop over the dependencies, the clock it waits on and the waker it asks for a pass over every vault
// after a round that gave a vault a new key. Waker may be nil.
func NewLoop(deps LoopDeps, clock ports.Clock, waker Waker) *Loop {
	return &Loop{
		rotate:   NewRotateVaultKeys(deps.Deps),
		clock:    clock,
		jitter:   deps.Jitter,
		signIns:  deps.SignIns,
		health:   deps.Health,
		waker:    waker,
		isFailed: false,
		isClean:  false,
	}
}

// Execute runs until ctx ends and returns its error. A failed round is shown to the person and waits from the upper half
// of its doubling backoff up to five minutes, or at least the Retry-After of a rate-limited answer. A round that fails with
// a terminal session error waits for the next sign-in that succeeds and resets the backoff. A round that gave a vault a new
// key asks the waker for a pass over every vault.
func (u *Loop) Execute(ctx context.Context) error {
	wait := roundInterval
	for {
		seen := u.signIns.CountSignIns()
		failure := u.runRound(ctx)
		if err := ctx.Err(); err != nil {
			return errors.Join(err, failure)
		}
		if isTerminal(failure) {
			if err := waitForSignIn(ctx, u.signIns.WatchSignIn(u.countOwnSignIn(failure, seen))); err != nil {
				return errors.Join(err, failure)
			}
			wait = roundInterval
			continue
		}
		delay := roundInterval
		if failure != nil {
			limited, _ := errors.AsType[session.RateLimitedError](failure)
			delay = max(u.pickWait(wait), limited.RetryAfter)
		} else {
			wait = roundInterval
		}
		if err := u.clock.Wait(ctx, delay); err != nil {
			return errors.Join(err, failure)
		}
		if failure != nil {
			wait = min(2*wait, longestWait)
		}
	}
}

func (u *Loop) runRound(ctx context.Context) error {
	rotated, failure := u.rotate.Execute(ctx)
	if rotated > 0 && u.waker != nil {
		u.waker.WakeAll()
	}
	u.report(ctx, failure)
	return failure
}

func (u *Loop) countOwnSignIn(failure error, seen uint64) uint64 {
	if errors.Is(failure, session.ErrUnauthenticated) && u.signIns.CountSignIns() > seen {
		return seen + 1
	}
	return seen
}

func isTerminal(err error) bool {
	return errors.As(err, new(session.DeviceRevokedError)) || errors.Is(err, session.ErrUpdateRequired) || errors.Is(err, session.ErrNoIdentity) ||
		errors.Is(err, session.ErrSyncNotChosen) || errors.Is(err, session.ErrUnauthenticated) || errors.Is(err, session.ErrAccountDeleted)
}

func waitForSignIn(ctx context.Context, signedIn <-chan struct{}) error {
	select {
	case <-signedIn:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (u *Loop) pickWait(d time.Duration) time.Duration {
	return d/2 + u.jitter.Pick(d-d/2)
}

func (u *Loop) report(ctx context.Context, failure error) {
	if failure == nil {
		if (u.isFailed || !u.isClean) && u.health.Clear(ctx, failedKey) == nil {
			u.isFailed, u.isClean = false, true
		}
		return
	}
	if ctx.Err() != nil || errors.Is(failure, session.ErrNoIdentity) || errors.Is(failure, session.ErrUnreachable) {
		return
	}
	detail := failure.Error()
	if runes := []rune(detail); len(runes) > maxDetail {
		detail = string(runes[:maxDetail])
	}
	if u.health.Report(ctx, health.Item{Key: failedKey, Severity: health.Warning, Text: failedText, Detail: detail}) == nil {
		u.isFailed = true
	}
}

func isRotatedFor(link vaultlink.Link, own session.Identity) bool {
	return link.GetNewestKeyEpoch() >= own.KeyEpoch
}
