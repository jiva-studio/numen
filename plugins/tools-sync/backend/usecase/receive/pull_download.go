package receive

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func (r *pullRun) download(ctx context.Context, stored *note.StoredRevision, meta note.Meta, stat domain.FileStat, isAbsent bool) error {
	rev := stored.Revision
	plain, err := r.fetch(ctx, rev, meta)
	if limited, isLimited := errors.AsType[share.RateLimitedError](err); isLimited {
		r.hold(stored.Seq)
		return fmt.Errorf("%w: retry after %s", errRateLimited, limited.RetryAfter)
	}
	if err != nil {
		return err
	}
	previous, isKnown := r.getRecord(rev.FileID)
	if err := r.write(ctx, meta.Path, plain, stat, isAbsent); err != nil {
		if errors.Is(err, host.ErrStale) || errors.Is(err, host.ErrAlreadyExists) {
			r.addConflict(meta.Path, stored.Seq)
			return nil
		}
		return err
	}
	r.setRecord(newPulledRecord(rev.FileID, meta.Path, meta.Hash, stored.ID))
	if err := r.deps.Records.WriteRecords(ctx, r.id, r.records); err != nil {
		return err
	}
	r.result.Applied = append(r.result.Applied, meta.Path)
	return r.retire(ctx, previous, isKnown, meta.Path, stored.Seq)
}

func (r *pullRun) write(ctx context.Context, path string, plain []byte, stat domain.FileStat, isAbsent bool) error {
	if isAbsent {
		return r.files.Create(ctx, path, plain)
	}
	_, err := r.files.Write(ctx, path, plain, stat)
	return err
}

func (r *pullRun) fetch(ctx context.Context, rev *note.Revision, meta note.Meta) ([]byte, error) {
	blob, err := r.deps.Shares.GetShareBlob(ctx, r.shareID, rev.BlobID)
	if err != nil {
		return nil, err
	}
	return note.OpenStoredBlob(meta, rev.FileID, rev.BlobHash, blob, r.deps.Opener.Open)
}
