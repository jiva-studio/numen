// Package assembly builds the use cases of the backend and the pass over a synced vault from their dependencies.
package assembly

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/transfers"
	sharedomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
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
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/open"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/prepare"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/push"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/push/changes"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/received"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/report"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/sharekeys"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/unrestored"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/upload"
)

// PassDeps are what a pass needs besides Deps: the transfers of the bodies of the files, the pause before many
// removals and the answers to it, the files missed before their removal is sent, and the settling of conflicts.
type PassDeps struct {
	Transfers    transfers.Deps
	Pauses       ports.Pauses
	Pending      ports.PausedStore
	Approvals    ports.Approvals
	Absences     localchanges.DetectState
	RemovalDelay func() time.Duration
	Conflicts    write.Resolver
}

// SharesReader reads the shares of a vault.
type SharesReader interface {
	Execute(ctx context.Context, id domain.VaultID) ([]sharedomain.Root, error)
}

// NewResolveDeletions returns the use case that takes the answer of the person to a pause.
func NewResolveDeletions(deps Deps, pass PassDeps) *deletions.ResolveDeletions {
	return deletions.NewResolveDeletions(newDeletionsDeps(deps, pass))
}

// NewGuard returns the guard of removals the steps of a pass ask.
func NewGuard(deps Deps, pass PassDeps) *deletions.GuardDeletions {
	return deletions.NewGuardDeletions(newDeletionsDeps(deps, pass))
}

// NewDownloads returns the use case that stages the files the pull brings down.
func NewDownloads(deps Deps, pass PassDeps) *download.DownloadFile {
	return download.NewDownloadFile(download.Deps{
		Blobs: pass.Transfers.DownloadBlobs, Cipher: deps.Remote.BlobDecoder, Entries: pass.Transfers.DownloadEntries, Records: deps.State, Host: deps.Host,
		Digests: pass.Transfers.Digests,
	})
}

func newDeletionsDeps(deps Deps, pass PassDeps) deletions.Deps {
	return deletions.Deps{Pending: pass.Pending, Approvals: pass.Approvals, Health: deps.Health, Clock: deps.Clock}
}

// NewSyncVault returns the pass over one vault with the use cases of its steps over the dependencies.
func NewSyncVault(deps Deps, pass PassDeps) *syncvault.SyncVault {
	return NewSyncVaultReading(deps, pass, NewReadShares(deps))
}

// NewSyncVaultReading is NewSyncVault with shares as the way to read the shares of a vault at the start of a pass.
func NewSyncVaultReading(deps Deps, pass PassDeps, shares SharesReader) *syncvault.SyncVault {
	downloads := pass.Transfers.Downloads
	if downloads == nil {
		downloads = NewDownloads(deps, pass)
	}
	commits := newCommitDeps(deps, pass)
	guard := NewGuard(deps, pass)
	reports := report.NewReporter(deps.Health, subscription.NewReadSubscription(subscription.Deps{Subscriptions: deps.Remote.Subscriptions}))
	catalogDeps := NewCatalogDeps(deps)
	register := registerAgain{connect: catalog.NewConnectVault(catalogDeps)}
	pulls := NewPullChanges(PullDeps{
		Revisions: deps.Remote.Revisions, Format: deps.Remote.RevisionFormat, Crypto: deps.Crypto, Host: deps.Host, State: deps.State,
		Unrestored: deps.Restore.Unrestored, Guard: guard, Clock: deps.Clock, Health: deps.Health, LazyHeavy: pass.Transfers.LazyHeavy,
		Retries: pass.Transfers.Retries, Blobs: pass.Transfers.DownloadBlobs, Opener: deps.Remote.BlobDecoder, Downloads: downloads, Conflicts: pass.Conflicts,
	})
	sharing := NewShareDeps(deps)
	keys := sharekeys.NewShareKeys(sharekeys.Deps{Shares: shares, Rewrap: share.NewRewrapFolder(sharing), Rotate: share.NewRotateDueKey(sharing), Health: deps.Health})
	recovery := newRecoveryDeps(deps, commits, shares)
	return syncvault.NewSyncVault(syncvault.Deps{
		Locker: deps.Locker, Links: deps.State,
		Received: received.NewSyncReceived(received.Deps{Receive: receive.NewPullShare(NewReceiveDeps(deps)), Health: deps.Health, Progress: deps.Progress, Clock: deps.Clock}),
		Open: open.NewOpenVault(open.Deps{
			Crypto: deps.Crypto, Forget: deps.Forget, Register: register, Rename: catalog.NewRenameRemoteVault(catalogDeps), Identity: deps.Identity,
			Chain: deps.Remote.Chain, Notes: deps.Notes, Shares: shares, Warnings: reports,
		}),
		Prepare: prepare.NewPrepare(prepare.Deps{
			Sweep: downloads, Pauses: pass.Pauses, Pull: pulls, Epochs: deps.Restore.Epochs, RecoverAccount: restore.NewRecoverAccount(recovery),
			RecoverVault: restore.NewRecoverVault(recovery), Forget: deps.Forget, Register: register, Settle: reports, Health: deps.Health,
			Unrestored: unrestored.NewReportUnrestored(unrestored.Deps{Unrestored: deps.Restore.Unrestored, Records: deps.State, Health: deps.Health, Clock: deps.Clock}),
		}),
		Keys:    keys,
		Push:    newPush(deps, pass, commits, keys, guard),
		Pull:    pulls,
		Reports: reports, Progress: deps.Progress, Clock: deps.Clock,
	})
}

func newCommitDeps(deps Deps, pass PassDeps) commit.Deps {
	uploads := upload.NewUploadFile(upload.Deps{
		Uploads: pass.Transfers.Uploads, Cipher: pass.Transfers.BlobEncoder, Entries: pass.Transfers.UploadEntries, Crypto: deps.Crypto, Host: deps.Host,
		Random: deps.Random, Digests: pass.Transfers.Digests,
	})
	return commit.Deps{
		Revisions: deps.Remote.Revisions, Format: deps.Remote.RevisionFormat, Blobs: pass.Transfers.BlobUploader, Sealer: pass.Transfers.BlobEncoder,
		Identity: deps.Identity, Crypto: deps.Crypto, Uploads: uploads, Random: deps.Random, Clock: deps.Clock,
	}
}

func newRecoveryDeps(deps Deps, commits commit.Deps, shares SharesReader) restore.Deps {
	return restore.Deps{
		Address: deps.Restore.Address, Epochs: deps.Restore.Epochs, Mirror: deps.Restore.Mirror, Catalog: deps.Restore.Catalog, CatalogFormat: deps.Restore.CatalogFormat,
		Chain: deps.Remote.Chain, Identity: deps.Identity, Revisions: deps.Remote.Revisions, RevisionFormat: deps.Remote.RevisionFormat, Blobs: deps.Restore.BlobLocations,
		Crypto: deps.Crypto, Host: deps.Host, State: deps.State, Commit: commit.NewCommitRevisions(commits), Remove: commit.NewCommitRemovals(commits), Clock: deps.Clock,
		Unrestored: deps.Restore.Unrestored, Shares: shares,
	}
}

func newPush(deps Deps, pass PassDeps, commits commit.Deps, keys *sharekeys.ShareKeys, guard *deletions.GuardDeletions) *push.Push {
	return push.NewPush(push.Deps{
		State: deps.State, Crypto: deps.Crypto, Host: deps.Host, Clock: deps.Clock,
		Changes: changes.NewReadChanges(changes.Deps{
			State:  deps.State,
			Scan:   localchanges.NewScanLocalChanges(localchanges.Deps{Host: deps.Host, State: deps.Progress, Clock: deps.Clock}),
			Detect: localchanges.NewDetectMoves(localchanges.DetectDeps{Host: deps.Host, State: pass.Absences, Clock: deps.Clock, Delay: pass.RemovalDelay}),
		}),
		Guard: guard, Move: commit.NewCommitMoves(commits), Remove: commit.NewCommitRemovals(commits), Commit: commit.NewCommitRevisions(commits), Keys: keys,
	})
}

// registerAgain registers a vault as a new synced vault with a fresh key.
type registerAgain struct{ connect *catalog.ConnectVault }

func (r registerAgain) Execute(ctx context.Context, id domain.VaultID) error {
	return r.connect.ExecuteHeld(ctx, catalog.ConnectInput{VaultID: id, Mode: catalog.ModeNew, RemoteID: ""})
}
