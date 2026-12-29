// Package pull brings the changes of a synced vault from the server into the vault on this device.
package pull

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// ErrCorruptBlob means a blob the server sent is not the one its revision names, or does not open.
var ErrCorruptBlob = note.ErrCorruptBlob

// State is what a pull keeps of the vault.
type State interface {
	ports.Links
	ports.Records
}

// Sweeper drops the downloads an earlier pull of the vault staged and left.
type Sweeper interface {
	Sweep(ctx context.Context, vault domain.VaultID) error
}

// Uploader drops the kept uploads of new files whose path a pulled file now holds.
type Uploader interface {
	DropNewFiles(ctx context.Context, vault domain.VaultID, remote []byte, records []transfer.FileRecord) error
}

// Pages reads the pages of revisions of one pull.
type Pages interface {
	Fetch(ctx context.Context, since uint64) (note.RevisionPage, error)
	CheckNext(pages int, since uint64, page note.RevisionPage) error
}

// Applier applies one page of revisions to the vault. ApplyDeclared applies only the declared files of a page, ahead of
// ApplyPage, for a vault that HasDeclared.
type Applier interface {
	HasDeclared() bool
	ApplyDeclared(ctx context.Context, page []*note.StoredRevision) error
	ApplyPage(ctx context.Context, page []*note.StoredRevision) error
}

// Removals is the removals of one pull that wait for the guard of the pass. ForgetAbsent reports whether the record of
// a file the whole listing does not hold goes.
type Removals interface {
	Settle(ctx context.Context) (bool, error)
	GetFloor() (uint64, bool)
	ForgetAbsent(ctx context.Context, record transfer.FileRecord) (bool, error)
}

// Report shows the files one pull did not apply.
type Report interface {
	ReportUnsaved(ctx context.Context) error
	ReportRollbacks(ctx context.Context) error
	ReportJumps(ctx context.Context) error
	ReportFailures(ctx context.Context) error
	AddFailure(path string, cause error) error
}

// Activator keeps which declared entries of a vault sync. Execute returns them, and whether the vault is to be
// listed again for them; FinishListing records that the listing was read.
type Activator interface {
	Execute(ctx context.Context, id domain.VaultID) (transfer.MaskSet, bool, error)
	FinishListing(ctx context.Context, id domain.VaultID) error
}

// RunState is what one pull read of the vault before it applies a page: the link, the keys and the records of the
// vault, its files waiting for a restore, and how far the pull got.
type RunState struct {
	Input      ports.PullInput
	Remote     []byte
	Link       *vaultlink.Link
	Keys       []vaultlink.VaultKey
	Unrestored []restore.UnrestoredFile
	Records    *transfer.Table
	Progress   *restore.Progress
	Declared   transfer.MaskSet
}

// RunParts are the pieces one pull reads and applies the pages with.
type RunParts struct {
	Pages    Pages
	Applier  Applier
	Removals Removals
	Report   Report
}

// RunBuilder builds the pieces of one pull over what the pull read.
type RunBuilder interface {
	Build(state RunState) RunParts
}

// Deps are what the use case needs.
type Deps struct {
	Crypto     ports.Crypto
	State      State
	Unrestored ports.UnrestoredFiles
	Downloads  Sweeper
	Uploads    Uploader
	Clock      ports.Clock
	Runs       RunBuilder
	Declared   Activator
}

// PullChanges reads the changes after the position of the vault and applies them.
type PullChanges struct {
	deps Deps
}

// NewPullChanges returns the use case over the dependencies.
func NewPullChanges(deps Deps) *PullChanges {
	return &PullChanges{deps: deps}
}

// Execute applies every change after the position kept in the link, unless the server announced a restore this device
// has not run or went back to an earlier state: then it applies nothing and the result says which. The position stops before the first file
// that is left as it was, so the next pull reads it again.
func (u *PullChanges) Execute(ctx context.Context, in ports.PullInput) (restore.PullResult, error) {
	declared, isListingNeeded, err := u.deps.Declared.Execute(ctx, in.VaultID)
	if err != nil {
		return restore.PullResult{}, err
	}
	link, err := u.deps.State.ReadLink(ctx, in.VaultID)
	if err != nil {
		return restore.PullResult{}, err
	}
	list, err := u.deps.State.ReadRecords(ctx, in.VaultID)
	if err != nil {
		return restore.PullResult{}, err
	}
	unrestored, err := u.deps.Unrestored.ReadUnrestoredFiles(ctx, in.VaultID)
	if err != nil {
		return restore.PullResult{}, err
	}
	remote, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return restore.PullResult{}, fmt.Errorf("read the remote id of the link: %w", err)
	}
	keys, err := vaultlink.OpenKeys(ctx, u.deps.Crypto, link)
	if err != nil {
		return restore.PullResult{}, err
	}
	state := RunState{
		Input: in, Remote: remote, Link: &link, Keys: keys, Unrestored: unrestored, Records: transfer.NewTable(list),
		Progress: restore.NewProgress(), Declared: declared,
	}
	r := &run{
		state: u.deps.State, uploads: u.deps.Uploads, clock: u.deps.Clock, vault: in.VaultID, remote: remote, link: &link, records: state.Records,
		progress: state.Progress, parts: u.deps.Runs.Build(state),
	}
	if err = u.deps.Downloads.Sweep(ctx, in.VaultID); err != nil {
		return state.Progress.GetResult(), err
	}
	read := u.readChanges(r)
	if isListingNeeded {
		read = u.listAgain(r, in.VaultID)
	}
	if err = read(ctx); err == nil && state.Progress.IsSame() {
		err = errors.Join(r.parts.Report.ReportRollbacks(ctx), r.parts.Report.ReportJumps(ctx))
	}
	return state.Progress.GetResult(), err
}

// readChanges reads the changes after the position of the vault. A first pull takes the declared files of the whole
// vault before its first note.
func (u *PullChanges) readChanges(r *run) func(context.Context) error {
	return func(ctx context.Context) error {
		if r.link.ServerSeq == 0 {
			if err := r.applyDeclaredFirst(ctx); err != nil || !r.progress.IsSame() {
				return err
			}
		}
		return r.execute(ctx)
	}
}

func (u *PullChanges) listAgain(r *run, id domain.VaultID) func(context.Context) error {
	return func(ctx context.Context) error {
		isListed, err := r.reconcileListing(ctx)
		if err != nil || !isListed {
			return err
		}
		return u.deps.Declared.FinishListing(ctx, id)
	}
}
