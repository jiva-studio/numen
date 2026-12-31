package groups

import (
	"io"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/download"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/localchanges"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/missingfiles"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/filelist"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/open"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/prepare"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/push"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/push/changes"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/push/internalchanges"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/received"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/unrestored"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/upload"
)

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
	Health     ports.LoggedHealth
	Unrestored ports.UnrestoredFiles
	Host       ports.Host
	Sent       ports.TransferProgress
}

// NewOpen returns the step that readies a vault for a pass; register connects it again under a fresh key when the
// server lost it, and warnings receive the authors it cannot verify.
func (g Passes) NewOpen(register open.Registrar, rename open.Renamer, shares open.SharesReader, warnings open.Warnings) *open.OpenVault {
	return open.NewOpenVault(open.Deps{
		Crypto: g.Crypto, Forget: g.Forget, Register: register, Rename: rename, Identity: g.Identity, Chain: g.Chain, Notes: g.Notes, Shares: shares,
		Warnings: warnings,
	})
}

// Recoverers are the steps that recover a vault after a restored server: the logs of the account, the keys of the vault
// and then its notes.
type Recoverers struct {
	Account prepare.AccountRecoverer
	Keys    prepare.VaultKeys
	Vault   prepare.VaultRecoverer
}

// NewPrepare returns the step that pulls and recovers before a pass sends anything, and warns of the files a restore
// could not bring back.
func (g Passes) NewPrepare(sweep prepare.Sweeper, pull prepare.Puller, recovery Recoverers, register prepare.Registrar, settle prepare.Settler) *prepare.Prepare {
	return prepare.NewPrepare(prepare.Deps{
		Sweep: sweep, Pauses: g.Pauses, Pull: pull, Epochs: g.Epochs, RecoverAccount: recovery.Account, Keys: recovery.Keys, RecoverVault: recovery.Vault,
		Forget: g.Forget, Register: register, Settle: settle, Health: g.Health,
		Unrestored: unrestored.NewReportUnrestoredFiles(unrestored.Deps{Unrestored: g.Unrestored, Records: g.State, Health: g.Health, Clock: g.Clock}),
	})
}

// NewReportCompleteList returns the step that tells the host when it knows every file of a vault.
func (g Passes) NewReportCompleteList(sightings ports.Sightings) *filelist.ReportCompleteList {
	return filelist.NewReportCompleteList(filelist.Deps{
		Host: g.Host, Records: g.State, Links: g.State, Sightings: sightings, Missing: missingfiles.NewListMissingFiles(g.Host, nil),
	})
}

// NewSyncReceivedShares returns the pass over a vault that receives a share, which pulls with receive and tells
// the host of the files of the share through files.
func (g Passes) NewSyncReceivedShares(receive received.Receiver, files received.FileList) *received.SyncReceivedShares {
	return received.NewSyncReceivedShares(received.Deps{Receive: receive, Files: files, Health: g.Health, Progress: g.Progress, Clock: g.Clock})
}

// NewPush returns the step that sends the changes of a vault, asking guard before it sends removals.
func (g Passes) NewPush(
	changes push.ChangesReader, guard push.Guard, move push.MoveCommitter, remove push.RemovalCommitter, files push.Committer, keys push.Keys,
) *push.Push {
	return push.NewPush(push.Deps{
		State: g.State, Crypto: g.Crypto, Host: g.Host, Clock: g.Clock, Changes: changes, Guard: guard, Move: move, Remove: remove, Keys: keys,
		Commit: push.NewLoggedCommitter(files, g.Health.Warn), Sent: g.Sent,
	})
}

// NewSyncVault returns the pass over one vault, run under the lock of the vault, over its steps.
func (g Passes) NewSyncVault(steps syncvault.Steps) *syncvault.SyncVault {
	return syncvault.NewSyncVault(syncvault.Deps{Locker: g.Locker, Links: g.State, Steps: steps, Progress: g.Progress, Clock: g.Clock})
}

// Deletions is what the pause before many removals and the answers of the person to it work with.
type Deletions struct {
	Pending ports.PausedStore
	Health  ports.Health
	Clock   ports.Clock
	Vaults  deletions.Vaults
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
	return deletions.Deps{Pending: g.Pending, Health: g.Health, Clock: g.Clock, Vaults: g.Vaults}
}

// Changes is what reading the changes of a vault on this device works with. Absences keeps the files missed before
// their removal is sent, and RemovalDelay is how long they are missed first. Pending holds the removals that wait for an
// answer. Settle is notified when a change left for later is old enough to send; it may be nil.
type Changes struct {
	Host         ports.Host
	State        State
	Sightings    ports.Sightings
	Clock        ports.Clock
	Absences     ports.Absences
	Pending      ports.PausedStore
	RemovalDelay func() time.Duration
	Settle       ports.SettleWaker
	Data         ports.Data
}

// NewReadChanges returns the step that lists what changed in a vault on this device, with the moves it detects.
func (g Changes) NewReadChanges() *changes.ReadChanges {
	return changes.NewReadChanges(changes.Deps{
		State:    g.State,
		Scan:     g.newScan(),
		Detect:   g.newDetect(),
		Internal: internalchanges.NewFindChanges(internalchanges.Deps{Data: g.Data, Host: g.Host}),
	})
}

// NewFindMoves returns the step that finds the files the person moved in a vault on this device.
func (g Changes) NewFindMoves() *localchanges.FindMoves {
	return localchanges.NewFindMoves(g.newScan(), g.newDetect())
}

func (g Changes) newScan() *localchanges.ScanLocalChanges {
	return localchanges.NewScanLocalChanges(localchanges.Deps{
		Host: g.Host, State: g.Sightings, Missing: missingfiles.NewListMissingFiles(g.Host, g.Pending), Clock: g.Clock, Settle: g.Settle,
	})
}

func (g Changes) newDetect() *localchanges.DetectMoves {
	return localchanges.NewDetectMoves(localchanges.DetectDeps{Host: g.Host, State: g.Absences, Clock: g.Clock, Delay: g.RemovalDelay, Settle: g.Settle})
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
	Metas          ports.Metas
	Host           ports.Host
	Random         io.Reader
	Clock          ports.Clock
	Sent           ports.TransferProgress
}

// NewCommitDeps returns the dependencies of the commits of files, moves and removals.
func (g Uploads) NewCommitDeps() commit.Deps {
	return commit.Deps{
		Revisions: g.Revisions, Format: g.RevisionFormat, Blobs: g.Uploader, Sealer: g.Encoder, Identity: g.Identity, Crypto: g.Crypto, Metas: g.Metas,
		Uploads: g.NewUploadFile(), Random: g.Random, Clock: g.Clock,
	}
}

// NewUploadFile returns the upload of the body of one file.
func (g Uploads) NewUploadFile() *upload.UploadFile {
	return upload.NewUploadFile(upload.Deps{
		Uploads: g.Uploads, Cipher: g.Encoder, Entries: g.Entries, Crypto: g.Crypto, Host: g.Host, Random: g.Random, Digests: g.Digests, Sent: g.Sent,
	})
}

// Downloads is what staging the files a pull brings down works with.
type Downloads struct {
	Blobs    ports.BlobReader
	Parts    ports.BlobParts
	Decoder  ports.BlobDecoder
	Entries  ports.DownloadEntries
	Records  ports.Records
	Host     ports.Host
	Digests  ports.Digests
	Clock    ports.Clock
	Progress ports.TransferProgress
}

// NewDownloads returns the use case that stages the files the pull brings down.
func (g Downloads) NewDownloads() *download.DownloadFile {
	return download.NewDownloadFile(download.Deps{
		Blobs: g.Blobs, Parts: g.Parts, Cipher: g.Decoder, Entries: g.Entries, Records: g.Records, Host: g.Host, Digests: g.Digests, Clock: g.Clock,
		Progress: g.Progress,
	})
}
