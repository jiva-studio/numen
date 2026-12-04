// Package assembly builds the use cases of the backend and the pass over a synced vault from their dependencies.
package assembly

import (
	"context"
	"io"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	sharedomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/download"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/localchanges"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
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

// PassDeps are what a pass over a vault is built from besides Deps, one group for each part of the pass that consumes
// it. Pull.Downloads can share its staging with fetch on demand; NewSyncVault gives Pull the guard of Deletions.
type PassDeps struct {
	Passes    Passes
	Deletions Deletions
	Changes   Changes
	Uploads   Uploads
	Downloads Downloads
	Pull      PullDeps
}

// Passes is what the pass over a vault and its own steps work with: readying the vault, pulling and recovering before
// anything is sent, the passes over received shares, the files a restore could not bring back, and the pushes.
type Passes struct {
	Locker     ports.VaultLocker
	State      State
	Progress   ports.Statuses
	Clock      ports.Clock
	Crypto     ports.Crypto
	Forget     ports.Forgetter
	Identity   ports.Identity
	Chain      ports.Chain
	Notes      ports.NoteHost
	Pauses     ports.Pauses
	Epochs     ports.Epochs
	Health     ports.Health
	Unrestored ports.UnrestoredFiles
	Host       ports.Host
}

func (g Passes) newOpen(uses open.Deps) *open.OpenVault {
	uses.Crypto, uses.Forget, uses.Identity, uses.Chain, uses.Notes = g.Crypto, g.Forget, g.Identity, g.Chain, g.Notes
	return open.NewOpenVault(uses)
}

func (g Passes) newPrepare(uses prepare.Deps) *prepare.Prepare {
	uses.Pauses, uses.Epochs, uses.Forget, uses.Health = g.Pauses, g.Epochs, g.Forget, g.Health
	uses.Unrestored = unrestored.NewReportUnrestoredFiles(unrestored.Deps{Unrestored: g.Unrestored, Records: g.State, Health: g.Health, Clock: g.Clock})
	return prepare.NewPrepare(uses)
}

func (g Passes) newReceived(receive received.Receiver) *received.SyncReceivedShares {
	return received.NewSyncReceivedShares(received.Deps{Receive: receive, Health: g.Health, Progress: g.Progress, Clock: g.Clock})
}

func (g Passes) newPush(uses push.Deps) *push.Push {
	uses.State, uses.Crypto, uses.Host, uses.Clock = g.State, g.Crypto, g.Host, g.Clock
	return push.NewPush(uses)
}

func (g Passes) newSyncVault(uses syncvault.Deps) *syncvault.SyncVault {
	uses.Locker, uses.Links, uses.Progress, uses.Clock = g.Locker, g.State, g.Progress, g.Clock
	return syncvault.NewSyncVault(uses)
}

// Deletions is what the pause before many removals and the answers of the person to it work with.
type Deletions struct {
	Pending   ports.PausedStore
	Approvals ports.Approvals
	Health    ports.Health
	Clock     ports.Clock
}

// NewGuard returns the guard of removals the steps of a pass ask.
func (g Deletions) NewGuard() *deletions.GuardDeletions {
	return deletions.NewGuardDeletions(g.getDeps())
}

// NewResolveDeletions returns the use case that takes the answer of the person to a pause.
func (g Deletions) NewResolveDeletions() *deletions.ResolveDeletions {
	return deletions.NewResolveDeletions(g.getDeps())
}

func (g Deletions) getDeps() deletions.Deps {
	return deletions.Deps{Pending: g.Pending, Approvals: g.Approvals, Health: g.Health, Clock: g.Clock}
}

// Changes is what reading the changes of a vault on this device works with. Absences keeps the files missed before
// their removal is sent, and RemovalDelay is how long they are missed first.
type Changes struct {
	Host         ports.Host
	State        State
	Sightings    ports.Sightings
	Clock        ports.Clock
	Absences     localchanges.DetectState
	RemovalDelay func() time.Duration
}

func (g Changes) newReadChanges() *changes.ReadChanges {
	return changes.NewReadChanges(changes.Deps{
		State:  g.State,
		Scan:   localchanges.NewScanLocalChanges(localchanges.Deps{Host: g.Host, State: g.Sightings, Clock: g.Clock}),
		Detect: localchanges.NewDetectMoves(localchanges.DetectDeps{Host: g.Host, State: g.Absences, Clock: g.Clock, Delay: g.RemovalDelay}),
	})
}

// Uploads is what the commits of a pass and the uploads of the bodies of their files work with.
type Uploads struct {
	Uploader       ports.BlobUploader
	Encoder        ports.BlobEncoder
	Uploads        ports.Uploads
	Entries        ports.UploadEntries
	Digests        ports.Digests
	Revisions      ports.RevisionHistory
	RevisionFormat note.RevisionFormat
	Identity       ports.Identity
	Crypto         ports.Crypto
	Host           ports.Host
	Random         io.Reader
	Clock          ports.Clock
}

// NewCommitDeps returns the dependencies of the commits of files, moves and removals.
func (g Uploads) NewCommitDeps() commit.Deps {
	uploads := upload.NewUploadFile(upload.Deps{
		Uploads: g.Uploads, Cipher: g.Encoder, Entries: g.Entries, Crypto: g.Crypto, Host: g.Host, Random: g.Random, Digests: g.Digests,
	})
	return commit.Deps{
		Revisions: g.Revisions, Format: g.RevisionFormat, Blobs: g.Uploader, Sealer: g.Encoder, Identity: g.Identity, Crypto: g.Crypto, Uploads: uploads,
		Random: g.Random, Clock: g.Clock,
	}
}

// Downloads is what staging the files a pull brings down works with.
type Downloads struct {
	Blobs   ports.BlobReader
	Decoder ports.BlobDecoder
	Entries ports.DownloadEntries
	Records ports.Records
	Host    ports.Host
	Digests ports.Digests
}

// NewDownloads returns the use case that stages the files the pull brings down.
func (g Downloads) NewDownloads() *download.DownloadFile {
	return download.NewDownloadFile(download.Deps{Blobs: g.Blobs, Cipher: g.Decoder, Entries: g.Entries, Records: g.Records, Host: g.Host, Digests: g.Digests})
}

// SharesReader reads the shares of a vault.
type SharesReader interface {
	Execute(ctx context.Context, id domain.VaultID) ([]sharedomain.Root, error)
}

// NewSyncVault returns the pass over one vault with the use cases of its steps over the dependencies.
func NewSyncVault(deps Deps, pass PassDeps) *syncvault.SyncVault {
	return NewSyncVaultReading(deps, pass, deps.Sharing.NewReadShares())
}

// NewSyncVaultReading is NewSyncVault with shares as the way to read the shares of a vault at the start of a pass.
func NewSyncVaultReading(deps Deps, pass PassDeps, shares SharesReader) *syncvault.SyncVault {
	guard := pass.Deletions.NewGuard()
	pulling := pass.Pull
	pulling.Guard = guard
	if pulling.Downloads == nil {
		pulling.Downloads = pass.Downloads.NewDownloads()
	}
	pulls := NewPullChanges(pulling)
	commits := pass.Uploads.NewCommitDeps()
	reports := report.NewReporter(pass.Passes.Health, deps.Billing.newReadSubscription())
	catalogDeps := deps.Catalogs.NewCatalogDeps()
	register := registerAgain{connect: catalog.NewConnectVault(catalogDeps)}
	sharing := deps.Sharing.NewShareDeps()
	keys := sharekeys.NewShareKeys(sharekeys.Deps{Shares: shares, Rewrap: share.NewRewrapFolder(sharing), Rotate: share.NewRotateDueKey(sharing), Health: pass.Passes.Health})
	recovery := deps.Recovery.newRecoveryDeps(commit.NewCommitRevisions(commits), commit.NewCommitRemovals(commits), shares)
	return pass.Passes.newSyncVault(syncvault.Deps{
		Received: pass.Passes.newReceived(receive.NewPullShare(deps.Receiving.NewReceiveDeps())),
		Open:     pass.Passes.newOpen(open.Deps{Register: register, Rename: catalog.NewRenameRemoteVault(catalogDeps), Shares: shares, Warnings: reports}),
		Prepare: pass.Passes.newPrepare(prepare.Deps{
			Sweep: pulling.Downloads, Pull: pulls, RecoverAccount: restore.NewRecoverAccount(recovery), RecoverVault: restore.NewRecoverVault(recovery),
			Register: register, Settle: reports,
		}),
		Keys: keys,
		Push: pass.Passes.newPush(push.Deps{
			Changes: pass.Changes.newReadChanges(), Guard: guard, Move: commit.NewCommitMoves(commits), Remove: commit.NewCommitRemovals(commits),
			Commit: commit.NewCommitRevisions(commits), Keys: keys,
		}),
		Pull:    pulls,
		Reports: reports,
	})
}

// registerAgain registers a vault as a new synced vault with a fresh key.
type registerAgain struct{ connect *catalog.ConnectVault }

func (r registerAgain) Execute(ctx context.Context, id domain.VaultID) error {
	return r.connect.ExecuteHeld(ctx, catalog.ConnectInput{VaultID: id, Mode: catalog.ModeNew, RemoteID: ""})
}
