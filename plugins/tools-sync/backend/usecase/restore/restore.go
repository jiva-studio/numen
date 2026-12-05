// Package restore brings the notes of this device back to a sync server that was restored from a backup: it
// checks the epoch the server announced, replays the logs of the account from the copy of this device and
// sends the notes the server lost.
package restore

import (
	"context"
	"errors"
	"fmt"

	hostdomain "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// ErrEpochUntrusted is domain.ErrEpochUntrusted: the announcement of the server has no valid certificate of a known root key.
var ErrEpochUntrusted = domain.ErrEpochUntrusted

// ErrDiverged is domain.ErrDiverged: a log on the server differs from the copy of this device, so nothing is replayed.
var ErrDiverged = domain.ErrDiverged

// ErrForeignJournal is domain.ErrForeignJournal: the copy of the catalog on this device is not a catalog the account chain trusts; it was dropped and nothing is replayed.
var ErrForeignJournal = domain.ErrForeignJournal

// SharesReader reads the shares of a vault.
type SharesReader interface {
	Execute(ctx context.Context, id hostdomain.VaultID) ([]share.Root, error)
}

// HeadReader reads the heads of the files of a vault the server holds.
type HeadReader interface {
	Read(ctx context.Context, vault transfer.Vault) (domain.ServerHeads, error)
}

// LocalFiles reads the files of a vault on this device.
type LocalFiles interface {
	ReadHashes(ctx context.Context, id hostdomain.VaultID, paths map[string]bool) (map[string]string, map[string]bool, error)
	ReadFile(ctx context.Context, id hostdomain.VaultID, action domain.Action) (transfer.File, bool, error)
}

// Sender sends files and removals of a vault to the server again.
type Sender interface {
	Send(ctx context.Context, target ports.RecoveryTarget, files []transfer.File) error
	Remove(ctx context.Context, target ports.RecoveryTarget, removals []transfer.FileRecord) ([]vaultlink.RemovedFile, error)
}

// AccountDeps are what RecoverAccount needs.
type AccountDeps struct {
	Epochs        ports.Epochs
	Mirror        ports.Mirror
	Catalog       ports.CatalogReplay
	CatalogFormat vaultlink.CatalogFormat
	Chain         ports.Chain
	Identity      ports.Identity
}

// VaultDeps are what RecoverVault needs.
type VaultDeps struct {
	Heads      HeadReader
	Files      LocalFiles
	Send       Sender
	Epochs     ports.Epochs
	Blobs      ports.BlobLocations
	Crypto     ports.Crypto
	State      State
	Clock      ports.Clock
	Unrestored ports.UnrestoredFiles
	Shares     SharesReader
}

// State is the link and the records of a vault.
type State interface {
	ports.Links
	ports.Records
}

// RecoverAccount requires an announcement that a known root key vouches for, unless the server holds no catalog entry at all, signs in again with the chain of this device and sends the catalog entries the server lost.
type RecoverAccount struct{ deps AccountDeps }

// NewRecoverAccount returns the use case over the dependencies.
func NewRecoverAccount(deps AccountDeps) *RecoverAccount { return &RecoverAccount{deps: deps} }

// Execute returns ErrEpochUntrusted for a missing announcement of a server that holds catalog entries, a forged or an expired one and ErrDiverged for a log that differs from
// the copy, and sends nothing in either case.
func (u *RecoverAccount) Execute(ctx context.Context) error {
	id, err := u.deps.Epochs.GetRestoreID(ctx)
	if err != nil {
		return err
	}
	if id == nil {
		if err := u.requireEmptyCatalog(ctx); err != nil {
			return err
		}
	}
	if err := u.deps.Chain.SendAccountChain(ctx); err != nil {
		return err
	}
	return u.replayCatalog(ctx)
}

func (u *RecoverAccount) requireEmptyCatalog(ctx context.Context) error {
	entries, err := u.deps.Catalog.GetEntries(ctx)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%w: the server announced no restore", ErrEpochUntrusted)
	}
	return nil
}

func (u *RecoverAccount) replayCatalog(ctx context.Context) error {
	cache, err := u.deps.Mirror.ReadJournal(ctx, domain.KindCatalog)
	if err != nil || len(cache.Entries) == 0 {
		return err
	}
	if err := u.checkAuthors(ctx, cache); err != nil {
		return u.dropForeign(ctx, err)
	}
	entries, err := u.deps.Catalog.GetEntries(ctx)
	if err != nil {
		return err
	}
	server := domain.Journal{Kind: domain.KindCatalog, Entries: make([][]byte, len(entries))}
	for i, entry := range entries {
		if server.Entries[i], err = u.deps.CatalogFormat.EncodeEntry(entry); err != nil {
			return err
		}
	}
	replay, err := domain.GetReplay(cache, server)
	if err != nil {
		return err
	}
	for _, raw := range replay {
		isCommitted, version, err := u.deps.Catalog.ReplayEntry(ctx, raw)
		if err != nil {
			return err
		}
		if !isCommitted {
			return fmt.Errorf("%w: another device appended entry %d first", ErrDiverged, version)
		}
	}
	return nil
}

func (u *RecoverAccount) checkAuthors(ctx context.Context, cache domain.Journal) error {
	entries := make([]*vaultlink.CatalogEntry, len(cache.Entries))
	for i, encoded := range cache.Entries {
		entry, err := u.deps.Catalog.DecodeEntry(encoded)
		if err != nil {
			return err
		}
		entries[i] = entry
	}
	authors, err := getAuthors(ctx, u.deps.Identity, u.deps.Chain)
	if err != nil {
		return err
	}
	if err := vaultlink.CheckCatalog(entries, authors, u.deps.CatalogFormat, trust.GetCatalogLogID()); err != nil {
		return fmt.Errorf("%w: %w", domain.ErrForeignJournal, err)
	}
	return nil
}

func (u *RecoverAccount) dropForeign(ctx context.Context, cause error) error {
	if !errors.Is(cause, domain.ErrForeignJournal) {
		return cause
	}
	if err := u.deps.Mirror.WriteJournal(ctx, domain.Journal{Kind: domain.KindCatalog, Entries: nil}); err != nil {
		return err
	}
	return cause
}

func getAuthors(ctx context.Context, device ports.Identity, chain ports.Chain) (trust.Authors, error) {
	own, err := device.GetPublicIdentity(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	stored, err := chain.GetAccountChain(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	return trust.NewAuthors(own.Chain, stored)
}
