package pull

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

func (r *run) reconcile(ctx context.Context) error {
	present := map[string]bool{}
	r.isListing = true
	for pages, since := 1, uint64(0); ; pages++ {
		page, err := r.deps.Revisions.GetPage(ctx, r.remote, since, 0)
		if err != nil {
			return err
		}
		for _, stored := range page.Changes {
			if stored != nil && stored.Revision != nil {
				present[string(stored.Revision.FileID)] = true
			}
		}
		if err := r.applyPage(ctx, page.Changes); err != nil {
			return err
		}
		r.next = page.NextSeq
		if err := r.save(ctx); err != nil {
			return err
		}
		if !page.HasMore {
			break
		}
		if err := r.deps.Format.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return err
		}
		since = page.NextSeq
	}
	r.isListing = false
	r.forgetAbsent(present)
	if err := r.save(ctx); err != nil {
		return err
	}
	return r.settleRemovals(ctx)
}

func (r *run) forgetAbsent(present map[string]bool) {
	for _, record := range slices.Clone(r.records) {
		if !present[string(record.FileID)] {
			r.link.MergeRetired([]vaultlink.RetiredFile{vaultlink.CreateRetiredFile(record.FileID, record.Version, r.deps.Clock.Now())})
			r.removeRecord(record.FileID)
		}
	}
}
