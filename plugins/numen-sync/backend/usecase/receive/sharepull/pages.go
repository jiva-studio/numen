package sharepull

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// pageState is the records of the vault and the result of one pull while it applies the pages.
type pageState struct {
	records  *transfer.Table
	progress *restore.Progress
}

// pageRun reads the pages of the changes of one share and saves the records and the cursor after each page.
type pageRun struct {
	shares  ports.ShareReader
	format  note.ShareRevisionFormat
	records ports.Records
	links   ports.Links
	id      domain.VaultID
	shareID []byte
	link    *vaultlink.Link
	applier Applier
	state   pageState
}

func (u *PullShare) pull(ctx context.Context, id domain.VaultID, link *vaultlink.Link, share openedShare, state pageState) error {
	keys, authors, err := u.followLog(ctx, id, link, share)
	if err != nil {
		return err
	}
	applier := u.deps.Runs.Build(RunState{
		VaultID: id, ShareRootID: share.rootID, Received: link.Received, Authors: authors, Keys: keys, Records: state.records,
		Progress: state.progress,
	})
	run := pageRun{
		shares: u.deps.Shares, format: u.deps.RevisionFormat, records: u.deps.Records, links: u.deps.Links, id: id, shareID: share.rootID, link: link,
		applier: applier, state: state,
	}
	return run.execute(ctx)
}

func (r pageRun) execute(ctx context.Context) error {
	since := r.link.ServerSeq
	var failures []error
	for pages := 1; ; pages++ {
		page, err := r.shares.GetSharePage(ctx, r.shareID, since, 0)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if page.IsReset {
			return errors.Join(append(failures, r.reconcile(ctx))...)
		}
		isStopped, failed, err := r.applyPage(ctx, page)
		failures = append(failures, failed...)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if err := r.save(ctx, page.NextSeq); err != nil {
			return errors.Join(append(failures, err)...)
		}
		if isStopped {
			return errors.Join(failures...)
		}
		if !page.HasMore {
			r.state.progress.FinishReading()
			return errors.Join(failures...)
		}
		if err := r.format.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return errors.Join(append(failures, err)...)
		}
		since = page.NextSeq
	}
}

func (r pageRun) reconcile(ctx context.Context) error {
	present := map[string]bool{}
	var failures []error
	for pages, since := 1, uint64(0); ; pages++ {
		page, err := r.shares.GetSharePage(ctx, r.shareID, since, 0)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		isStopped, failed, err := r.applyListedPage(ctx, page, present)
		failures = append(failures, failed...)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if isStopped {
			return errors.Join(failures...)
		}
		if !page.HasMore {
			return errors.Join(append(failures, r.removeAbsent(ctx, present, page.NextSeq))...)
		}
		if err := r.format.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return errors.Join(append(failures, err)...)
		}
		since = page.NextSeq
	}
}

func (r pageRun) applyListedPage(ctx context.Context, page note.SharePage, present map[string]bool) (bool, []error, error) {
	for _, change := range page.Changes {
		if change != nil {
			present[string(change.Stored.GetFileID())] = true
		}
	}
	isStopped, failed, err := r.applyPage(ctx, page)
	if err == nil {
		err = r.records.WriteRecords(ctx, r.id, r.state.records.List())
	}
	return isStopped, failed, err
}

func (r pageRun) removeAbsent(ctx context.Context, present map[string]bool, next uint64) error {
	if err := r.applier.RemoveAbsent(ctx, present); err != nil {
		return errors.Join(err, r.records.WriteRecords(ctx, r.id, r.state.records.List()))
	}
	if err := r.save(ctx, next); err != nil {
		return err
	}
	r.state.progress.FinishReading()
	return nil
}

func (r pageRun) applyPage(ctx context.Context, page note.SharePage) (bool, []error, error) {
	var failed []error
	for _, change := range page.Changes {
		err := r.applier.Apply(ctx, change)
		if errors.Is(err, domainshare.ErrRateLimited) {
			return true, failed, nil
		}
		if note.IsBlobFailure(err) {
			failed = append(failed, err)
			continue
		}
		if err != nil {
			return false, failed, err
		}
	}
	return false, failed, nil
}

func (r pageRun) save(ctx context.Context, next uint64) error {
	if err := r.records.WriteRecords(ctx, r.id, r.state.records.List()); err != nil {
		return err
	}
	r.state.progress.Advance(next)
	r.link.ServerSeq = r.state.progress.GetPosition()
	return writeLink(ctx, r.links, r.id, *r.link)
}
