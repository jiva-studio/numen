package indexing

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// WriteRecorder holds the paths written through the index while a walk reads a vault.
type WriteRecorder interface {
	// StartRecording starts holding the paths, for the length of one walk.
	StartRecording()
	// StopRecording returns every path held and ends the holding.
	StopRecording() []string
}

// VaultOpener opens a vault for this installation: the walk that brings the
// index up to date with it, the watch that keeps it up to date while open,
// the reconciliation a write requests, the sweep of the text versions of the paths it no longer holds and
// of the temporary copies saves that did not finish left.
type VaultOpener struct {
	ShouldRebuild bool

	watcher  VaultWatcher
	scan     Rebuildable
	Buffered WriteRecorder
	Refresh  Refresher
	sweep    sweeper
}

// TempFiles deletes the temporary copies that saves which did not finish left in a vault.
type TempFiles interface {
	RemoveTempFiles(ctx context.Context, v domain.Vault) error
}

type sweeper interface {
	removeLeftovers(ctx context.Context, v domain.Vault) error
}

type vaultSweep struct {
	versions *SweepVersions
	temps    TempFiles
}

func (s vaultSweep) removeLeftovers(ctx context.Context, v domain.Vault) error {
	return errors.Join(s.versions.Execute(ctx, v), s.temps.RemoveTempFiles(ctx, v))
}

// Rebuildable is the walk of a vault, which can be set to rebuild the index instead of trusting it.
type Rebuildable interface {
	SetRebuild(rebuild bool) Scan
}

// ConfigureVaultOpener constructs a VaultOpener with the given watcher, scan, buffered repository, refresh,
// sweep and temporary copies.
func ConfigureVaultOpener(
	watcher VaultWatcher, scan Rebuildable, buffered WriteRecorder, refresh Refresher, sweep *SweepVersions, temps TempFiles,
) *VaultOpener {
	return &VaultOpener{
		watcher:  watcher,
		scan:     scan,
		Buffered: buffered,
		Refresh:  refresh,
		sweep:    vaultSweep{versions: sweep, temps: temps},
	}
}

// GetRefresh brings named notes up to date, through whatever is following the vault they are in.
func (o *VaultOpener) GetRefresh() Refresher { return o.Refresh }

// GetScan returns the walk this opener makes, for a caller that re-reads the vault.
func (o *VaultOpener) GetScan() Scan { return o.scan.SetRebuild(o.ShouldRebuild) }

// Begin opens the vault: the watch is started, and Read is the walk beside it. changed receives what the
// watch collects and errorHandler the errors it meets; a nil one receives nothing.
func (o *VaultOpener) Begin(
	ctx context.Context, v domain.Vault, changed func(VaultChanges), errorHandler window.ErrorHandler,
) *OpenVault {
	scan := o.GetScan()
	follow := NewFollow(o.watcher, o.Refresh, scan, changed, errorHandler)
	open := &OpenVault{
		buffered:     o.Buffered,
		refresh:      o.Refresh,
		scan:         scan,
		sweep:        o.sweep,
		vault:        v,
		errorHandler: errorHandler,
	}
	watching, err := follow.Begin(ctx, v)
	if err == nil {
		open.watching = watching
		open.unwatchedFolders = watching.unwatched
	}
	open.unwatched = err
	return open
}

type OpenVault struct {
	buffered     WriteRecorder
	refresh      Refresher
	scan         progressScanner
	sweep        sweeper
	vault        domain.Vault
	errorHandler window.ErrorHandler
	watching     runner
	unwatched    error

	unwatchedFolders <-chan error
}

// progressScanner reads a whole vault into the index and reports its progress.
type progressScanner interface {
	ScanWithProgress(
		ctx context.Context, v domain.Vault, onProgress func(vaultreading.ScanResult),
	) (vaultreading.ScanResult, error)
}

// runner acts on what a watch collects.
type runner interface {
	Run(ctx context.Context)
}

// GetUnwatchedReason is why the vault is not being followed, and nothing while it is.
func (o *OpenVault) GetUnwatchedReason() error { return o.unwatched }

// GetUnwatchedFolders yields why folders of a followed vault are not watched.
func (o *OpenVault) GetUnwatchedFolders() <-chan error { return o.unwatchedFolders }

// Read traverses the vault into the index and returns what the walk did. It then deletes the text versions of the
// paths the index and the vault no longer hold, and the temporary copies saves that did not finish left.
func (o *OpenVault) Read(ctx context.Context, during func()) (vaultreading.ScanResult, error) {
	o.buffered.StartRecording()

	var onProgress func(vaultreading.ScanResult)
	if during != nil {
		onProgress = func(vaultreading.ScanResult) { during() }
	}
	res, err := o.scan.ScanWithProgress(ctx, o.vault, onProgress)

	recSession := o.buffered.StopRecording()
	if err != nil {
		return res, err
	}
	if _, err := o.refresh.Execute(ctx, o.vault, recSession); err != nil {
		o.handleError(err)
	}
	if err := o.sweep.removeLeftovers(ctx, o.vault); err != nil {
		o.handleError(err)
	}
	return res, nil
}

// Run acts on everything the watch collects, and goes on until ctx is done or the watch stops.
func (o *OpenVault) Run(ctx context.Context) {
	if o.watching == nil {
		return
	}
	o.watching.Run(ctx)
}

func (o *OpenVault) handleError(err error) {
	if o.errorHandler != nil {
		o.errorHandler(err)
	}
}
