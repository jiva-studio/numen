// Package assembly builds the use cases of the backend and the pass over a synced vault from their dependencies.
package assembly

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	sharedomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/filelist"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/report"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/sharekeys"
)

// PassDeps are what a pass over a vault is built from besides Deps, one group for each part of the pass that consumes
// it. Pull.Downloads can share its staging with fetch on demand; NewSyncVault gives Pull the guard of Deletions
// and the moves of Changes.
type PassDeps struct {
	Passes    groups.Passes
	Deletions groups.Deletions
	Changes   groups.Changes
	Uploads   groups.Uploads
	Downloads groups.Downloads
	Pull      groups.Pulls
}

// SharesReader reads the shares of a vault.
type SharesReader interface {
	Execute(ctx context.Context, id domain.VaultID) ([]sharedomain.Root, error)
}

// NewSyncVault returns the pass over one vault with the use cases of its steps over the dependencies.
func NewSyncVault(deps Deps, pass PassDeps) *syncvault.SyncVault {
	return NewSyncVaultReading(deps, pass, deps.Shares.NewReadShares())
}

// NewSyncVaultReading is NewSyncVault with shares as the way to read the shares of a vault at the start of a pass.
func NewSyncVaultReading(deps Deps, pass PassDeps, shares SharesReader) *syncvault.SyncVault {
	guard := pass.Deletions.NewGuard()
	pulling := pass.Pull
	pulling.Guard, pulling.Moves = guard, pass.Changes.NewFindMoves()
	if pulling.Downloads == nil {
		pulling.Downloads = pass.Downloads.NewDownloads()
	}
	pulls := pulling.NewPullChanges(pass.Uploads.NewUploadFile())
	commits := pass.Uploads.NewCommitDeps()
	reports := report.NewReporter(pass.Passes.Health, deps.Subscription.NewReadSubscription(), deps.Subscription.AccountPluginID)
	catalogDeps := deps.Catalogs.NewCatalogDeps()
	register := registerAgain{connect: catalog.NewConnectVault(catalogDeps)}
	sharing := deps.Shares.NewShareDeps()
	keys := sharekeys.NewShareKeys(sharekeys.Deps{Shares: shares, Rewrap: share.NewRewrapFolder(sharing), Rotate: share.NewRotateDueKey(sharing), Health: pass.Passes.Health})
	recovery := deps.Recovery.NewVaultDeps(commit.NewCommitRevisions(commits), commit.NewCommitRemovals(commits), shares)
	recoverers := groups.Recoverers{
		Account: deps.Recovery.NewRecoverAccount(), Keys: rotatevaultkeys.NewReconcileVaultKeys(deps.Keys.NewRotateDeps()), Vault: restore.NewRecoverVault(recovery),
	}
	steps := pass.Passes
	files := steps.NewReportCompleteList(pass.Changes.Sightings)
	return steps.NewSyncVault(syncvault.Steps{
		Received: steps.NewSyncReceivedShares(deps.ReceivedShares.NewPullShare(), files),
		Open:     steps.NewOpen(register, catalog.NewRenameRemoteVault(catalogDeps), shares, reports),
		Prepare:  steps.NewPrepare(pulling.Downloads, pulls, recoverers, register, reports),
		Keys:     keys,
		VaultKey: rotatevaultkeys.NewRotateVaultKeys(deps.Keys.NewRotateDeps()),
		Push: steps.NewPush(
			pass.Changes.NewReadChanges(), guard, commit.NewCommitMoves(commits), commit.NewCommitRemovals(commits), commit.NewCommitRevisions(commits), keys,
		),
		Pull:    pulls,
		Reports: passReports{Reporter: reports, files: files},
	})
}

// passReports keeps the warnings of a pass and tells the host of the files of the vault.
type passReports struct {
	*report.Reporter
	files *filelist.ReportCompleteList
}

func (r passReports) PutFileList(ctx context.Context, id domain.VaultID) error {
	return r.files.PutFileList(ctx, id)
}

func (r passReports) ReportFileList(ctx context.Context, id domain.VaultID, at time.Time) error {
	return r.files.Execute(ctx, id, at)
}

// registerAgain registers a vault as a new synced vault with a fresh key.
type registerAgain struct{ connect *catalog.ConnectVault }

func (r registerAgain) Execute(ctx context.Context, id domain.VaultID) error {
	return r.connect.ExecuteHeld(ctx, catalog.ConnectInput{VaultID: id, Mode: catalog.ModeNew, RemoteID: ""})
}
