package pull

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

func (r *run) reconcile(ctx context.Context) error {
	present, isComplete, err := r.readListing(ctx)
	if err != nil || !isComplete {
		return err
	}
	r.forgetAbsent(present)
	if err := r.save(ctx); err != nil {
		return err
	}
	return r.finish(ctx)
}

func (r *run) readListing(ctx context.Context) (map[string]bool, bool, error) {
	present := map[string]bool{}
	r.isListing = true
	defer func() { r.isListing = false }()
	for pages, since := 1, uint64(0); ; pages++ {
		page, err := r.fetchPage(ctx, since)
		if err != nil {
			return nil, false, err
		}
		if r.result.Verdict != restore.Same {
			return nil, false, nil
		}
		for _, stored := range page.Changes {
			present[string(stored.GetFileID())] = true
		}
		if err := r.applyPage(ctx, page.Changes); err != nil {
			return nil, false, err
		}
		r.next = page.NextSeq
		if err := r.save(ctx); err != nil {
			return nil, false, err
		}
		if !page.HasMore {
			return present, true, nil
		}
		if err := r.deps.Format.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return nil, false, err
		}
		since = page.NextSeq
	}
}

func (r *run) forgetAbsent(present map[string]bool) {
	for _, record := range slices.Clone(r.records) {
		if !present[string(record.FileID)] {
			r.link.MergeRetired([]vaultlink.RetiredFile{vaultlink.CreateRetiredFile(record.FileID, record.Version, r.deps.Clock.Now())})
			r.removeRecord(record.FileID)
		}
	}
}
