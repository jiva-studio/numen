package pull

import (
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const maxListingReads = 2

var errListingChanged = errors.New("the vault changed during the full listing")

// run is one pull of one vault.
type run struct {
	state    State
	uploads  Uploader
	clock    ports.Clock
	vault    domain.VaultID
	remote   []byte
	link     *vaultlink.Link
	records  *transfer.Table
	progress *restore.Progress
	parts    RunParts
}

func (r *run) execute(ctx context.Context) error {
	since := r.link.ServerSeq
	for pages := 1; ; pages++ {
		current, err := r.parts.Pages.Fetch(ctx, since)
		if err != nil {
			return err
		}
		if !r.progress.IsSame() {
			return nil
		}
		if current.IsReset {
			return r.reconcile(ctx)
		}
		if err := r.parts.Applier.ApplyPage(ctx, current.Changes); err != nil {
			return errors.Join(err, r.saveRecords(ctx))
		}
		r.progress.Advance(current.NextSeq)
		if err := r.savePageProgress(ctx, since, current); err != nil {
			return err
		}
		if !current.HasMore {
			return r.finish(ctx)
		}
		if err := r.parts.Pages.CheckNext(pages, since, current); err != nil {
			return err
		}
		since = current.NextSeq
	}
}

func (r *run) savePageProgress(ctx context.Context, since uint64, current note.RevisionPage) error {
	if len(current.Changes) == 0 && current.NextSeq == since && !r.link.HasExpiredFloors(r.clock.Now()) {
		return nil
	}
	return r.save(ctx)
}

func (r *run) finish(ctx context.Context) error {
	isSettled, err := r.parts.Removals.Settle(ctx)
	if err != nil {
		return err
	}
	if isSettled {
		if err := r.save(ctx); err != nil {
			return err
		}
	}
	if _, isWaiting := r.parts.Removals.GetFloor(); !isWaiting {
		r.progress.FinishReading()
	}
	if err := r.parts.Report.ReportUnsaved(ctx); err != nil {
		return err
	}
	return r.parts.Report.ReportFailures(ctx)
}

func (r *run) saveRecords(ctx context.Context) error {
	if err := r.state.WriteRecords(ctx, r.vault, r.records.List()); err != nil {
		return err
	}
	return r.uploads.DropNewFiles(ctx, r.vault, r.remote, r.records.List())
}

func (r *run) save(ctx context.Context) error {
	if err := r.saveRecords(ctx); err != nil {
		return err
	}
	r.link.ServerSeq = r.progress.GetPosition()
	if floor, isWaiting := r.parts.Removals.GetFloor(); isWaiting {
		r.link.ServerSeq = min(r.link.ServerSeq, floor)
	}
	return r.state.UpdateLink(ctx, r.vault, func(fresh *vaultlink.Link) error {
		fresh.ServerSeq = r.link.ServerSeq
		fresh.MergeRetired(r.link.Retired)
		fresh.PruneFloors(r.clock.Now())
		return nil
	})
}

func (r *run) reconcile(ctx context.Context) error {
	_, err := r.reconcileListing(ctx)
	return err
}

func (r *run) applyDeclaredFirst(ctx context.Context) error {
	if !r.parts.Applier.HasDeclared() {
		return nil
	}
	for pages, since := 1, uint64(0); ; pages++ {
		current, err := r.parts.Pages.Fetch(ctx, since)
		if err != nil || !r.progress.IsSame() {
			return err
		}
		if err := r.parts.Applier.ApplyDeclared(ctx, current.Changes); err != nil {
			return errors.Join(err, r.saveRecords(ctx))
		}
		if err := r.saveRecords(ctx); err != nil {
			return err
		}
		if !current.HasMore {
			return nil
		}
		if err := r.parts.Pages.CheckNext(pages, since, current); err != nil {
			return err
		}
		since = current.NextSeq
	}
}

func (r *run) reconcileListing(ctx context.Context) (bool, error) {
	if err := r.applyDeclaredFirst(ctx); err != nil || !r.progress.IsSame() {
		return false, err
	}
	present, isComplete, err := r.readListing(ctx)
	if err != nil || !isComplete {
		return false, err
	}
	isWhole, err := r.forgetAbsent(ctx, present)
	if err != nil {
		return false, errors.Join(err, r.saveRecords(ctx))
	}
	// The position stays before the listing while a file is left, so the next pull reads the whole vault again.
	if !isWhole {
		r.progress.Hold(r.link.ServerSeq + 1)
	}
	if err := r.save(ctx); err != nil {
		return false, err
	}
	return isWhole, r.finish(ctx)
}

func (r *run) readListing(ctx context.Context) (map[string]bool, bool, error) {
	for range maxListingReads {
		present, isComplete, err := r.readListingPages(ctx)
		if !errors.Is(err, errListingChanged) {
			return present, isComplete, err
		}
	}
	return nil, false, errListingChanged
}

func (r *run) readListingPages(ctx context.Context) (map[string]bool, bool, error) {
	present := map[string]bool{}
	var firstHead uint64
	for pages, since := 1, uint64(0); ; pages++ {
		current, err := r.parts.Pages.Fetch(ctx, since)
		if err != nil || !r.progress.IsSame() {
			return nil, false, err
		}
		if since == 0 {
			firstHead = current.HeadSeq
		}
		// A stable listing can repeat the reset on its later pages. A newer head can include the removal of a file already read.
		if current.IsReset && current.HeadSeq > firstHead {
			return nil, false, errListingChanged
		}
		if err := r.applyListedPage(ctx, current, present); err != nil {
			return nil, false, err
		}
		if !current.HasMore {
			return present, true, nil
		}
		if err := r.parts.Pages.CheckNext(pages, since, current); err != nil {
			return nil, false, err
		}
		since = current.NextSeq
	}
}

func (r *run) applyListedPage(ctx context.Context, current note.RevisionPage, present map[string]bool) error {
	for _, stored := range current.Changes {
		present[string(stored.GetFileID())] = true
	}
	if err := r.parts.Applier.ApplyPage(ctx, current.Changes); err != nil {
		return err
	}
	r.progress.Advance(current.NextSeq)
	return r.saveRecords(ctx)
}

func (r *run) forgetAbsent(ctx context.Context, present map[string]bool) (bool, error) {
	isWhole := true
	for _, record := range slices.Clone(r.records.List()) {
		if present[string(record.FileID)] {
			continue
		}
		isForgotten, err := r.parts.Removals.ForgetAbsent(ctx, record)
		if err != nil {
			if ctx.Err() != nil || !transfer.IsInternal(record.Path) {
				return false, err
			}
			if err := r.parts.Report.AddFailure(record.Path, err); err != nil {
				return false, err
			}
			isWhole = false
			continue
		}
		if !isForgotten {
			continue
		}
		r.link.MergeRetired([]vaultlink.RetiredFile{vaultlink.CreateRetiredFile(record.FileID, record.Version, r.clock.Now())})
		r.records.Remove(record.FileID)
	}
	return isWhole, nil
}
