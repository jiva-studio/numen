// Package restore brings the notes of this device back to a sync server that was restored from a backup: it
// checks the epoch the server announced, replays the logs of the account from the copy of this device and
// sends the notes the server lost.
package restore

import (
	"context"
	"errors"
	"fmt"

	hostdomain "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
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

// Committer commits notes to the server.
type Committer interface {
	Execute(ctx context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error)
}

// Remover commits the removal of notes to the server.
type Remover interface {
	Execute(ctx context.Context, in transfer.RemoveInput) ([]ports.CommitOutcome, error)
}

// SharesReader reads the shares of a vault.
type SharesReader interface {
	Execute(ctx context.Context, id hostdomain.VaultID) ([]share.Root, error)
}

// Deps are what the use cases need. Address is the address of the server, the name its key is pinned under.
type Deps struct {
	Address        string
	Epochs         ports.Epochs
	Mirror         ports.Mirror
	Catalog        ports.CatalogReplay
	CatalogFormat  vaultlink.CatalogFormat
	Chain          ports.Chain
	Identity       ports.Identity
	Revisions      ports.RevisionReader
	RevisionFormat note.RevisionFormat
	Blobs          ports.BlobLocations
	Crypto         ports.Crypto
	Host           ports.Host
	State          State
	Commit         Committer
	Remove         Remover
	Clock          ports.Clock
	Unrestored     ports.UnrestoredFiles
	Shares         SharesReader
}

// State is the link and the records of a vault.
type State interface {
	ports.Links
	ports.Records
}

// RecoverAccount requires an announcement that a known root key vouches for, unless the server holds no catalog entry at all, signs in again with the chain of this device and sends the catalog entries the server lost.
type RecoverAccount struct{ deps Deps }

// NewRecoverAccount returns the use case over the dependencies.
func NewRecoverAccount(deps Deps) *RecoverAccount { return &RecoverAccount{deps: deps} }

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
