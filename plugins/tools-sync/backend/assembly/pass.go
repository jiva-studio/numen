// Package assembly builds the use cases of the backend and the pass over a synced vault from the dependencies of a pass.
package assembly

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/download"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/localchanges"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/write"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/upload"
)

// PassDeps configure a sync pass and its file transfers. Downloads can share staging with fetch on demand.
type PassDeps struct {
	syncvault.Deps
	BlobUploader    ports.BlobUploader
	BlobEncoder     ports.BlobEncoder
	Uploads         ports.Uploads
	UploadEntries   ports.UploadEntries
	DownloadBlobs   ports.BlobReader
	DownloadEntries ports.DownloadEntries
	Pending         ports.PausedStore
	Approvals       ports.Approvals
	Absences        localchanges.DetectState
	RemovalDelay    func() time.Duration
	Digests         ports.Digests
	Conflicts       write.Resolver
	LazyHeavy       bool
	Downloads       *download.DownloadFile
	Retries         *transfer.Retries
}

// NewResolveDeletions returns the use case that takes the answer of the person to a pause.
func NewResolveDeletions(deps PassDeps) *deletions.ResolveDeletions {
	return deletions.NewResolveDeletions(newDeletionsDeps(deps))
}

// NewGuard returns the guard of removals the steps of a pass ask.
func NewGuard(deps PassDeps) *deletions.GuardDeletions {
	return deletions.NewGuardDeletions(newDeletionsDeps(deps))
}

// NewDownloads returns the use case that stages the files the pull brings down.
func NewDownloads(deps PassDeps) *download.DownloadFile {
	return download.NewDownloadFile(download.Deps{Blobs: deps.DownloadBlobs, Cipher: deps.BlobDecoder, Entries: deps.DownloadEntries, Records: deps.State, Host: deps.Host, Digests: deps.Digests})
}

func newDeletionsDeps(deps PassDeps) deletions.Deps {
	return deletions.Deps{Pending: deps.Pending, Approvals: deps.Approvals, Health: deps.Health, Clock: deps.Clock}
}

// NewSyncVault returns the pass over one vault with the use cases of its steps over the dependencies.
func NewSyncVault(deps PassDeps) *syncvault.SyncVault {
	return NewSyncVaultReading(deps, NewReadShares(deps.Deps))
}

// NewSyncVaultReading is NewSyncVault with shares as the way to read the shares of a vault at the start of a pass.
func NewSyncVaultReading(deps PassDeps, shares syncvault.SharesReader) *syncvault.SyncVault {
	downloads := deps.Downloads
	if downloads == nil {
		downloads = NewDownloads(deps)
	}
	uploads := upload.NewUploadFile(upload.Deps{
		Uploads: deps.Uploads, Cipher: deps.BlobEncoder, Entries: deps.UploadEntries, Crypto: deps.Crypto, Host: deps.Host, Random: deps.Random, Digests: deps.Digests,
	})
	guard := NewGuard(deps)
	commitDeps := commit.Deps{
		Revisions: deps.Revisions, Format: deps.RevisionFormat, Blobs: deps.BlobUploader, Sealer: deps.BlobEncoder,
		Identity: deps.Identity, Crypto: deps.Crypto, Uploads: uploads, Random: deps.Random, Clock: deps.Clock,
	}
	recovery := restore.Deps{
		Address: deps.Restore.Address, Epochs: deps.Restore.Epochs, Mirror: deps.Restore.Mirror,
		Catalog: deps.Restore.Catalog, CatalogFormat: deps.Restore.CatalogFormat, Chain: deps.Chain, Identity: deps.Identity,
		Revisions: deps.Revisions, RevisionFormat: deps.RevisionFormat, Blobs: deps.Restore.BlobLocations, Crypto: deps.Crypto, Host: deps.Host,
		State: deps.State, Commit: commit.NewCommitRevisions(commitDeps), Remove: commit.NewCommitRemovals(commitDeps), Clock: deps.Clock,
		Unrestored: deps.Restore.Unrestored, Shares: shares,
	}
	recoverAccount := restore.NewRecoverAccount(recovery)
	sharing := NewShareDeps(deps.Deps)
	return syncvault.NewSyncVault(deps.Deps, syncvault.Steps{
		Register: registerAgain{connect: catalog.NewConnectVault(NewCatalogDeps(deps.Deps))},
		Rename:   catalog.NewRenameRemoteVault(NewCatalogDeps(deps.Deps)),
		Sweep:    downloads,
		Pull: NewPullChanges(PullDeps{
			Revisions: deps.Revisions, Format: deps.RevisionFormat, Crypto: deps.Crypto, Host: deps.Host, State: deps.State,
			Unrestored: deps.Restore.Unrestored, Guard: guard, Clock: deps.Clock, Health: deps.Health, LazyHeavy: deps.LazyHeavy,
			Retries: deps.Retries, Blobs: deps.DownloadBlobs, Opener: deps.BlobDecoder, Downloads: downloads, Conflicts: deps.Conflicts,
		}),
		Scan:           localchanges.NewScanLocalChanges(localchanges.Deps{Host: deps.Host, State: deps.Progress, Clock: deps.Clock}),
		Detect:         localchanges.NewDetectMoves(localchanges.DetectDeps{Host: deps.Host, State: deps.Absences, Clock: deps.Clock, Delay: deps.RemovalDelay}),
		Commit:         commit.NewCommitRevisions(commitDeps),
		Move:           commit.NewCommitMoves(commitDeps),
		Remove:         commit.NewCommitRemovals(commitDeps),
		Guard:          guard,
		Subscription:   subscription.NewReadSubscription(subscription.Deps{Subscriptions: deps.Subscriptions}),
		RecoverAccount: recoverAccount,
		RecoverVault:   restore.NewRecoverVault(recovery),
		Shares:         shares,
		Rewrap:         share.NewRewrapFolder(sharing),
		Rotate:         share.NewRotateDueKey(sharing),
		Receive:        receive.NewPullShare(NewReceiveDeps(deps.Deps)),
	})
}

// registerAgain registers a vault as a new synced vault with a fresh key.
type registerAgain struct{ connect *catalog.ConnectVault }

func (r registerAgain) Execute(ctx context.Context, id domain.VaultID) error {
	return r.connect.ExecuteHeld(ctx, catalog.ConnectInput{VaultID: id, Mode: catalog.ModeNew, RemoteID: ""})
}
