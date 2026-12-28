package shareapply

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
)

func (a *Applier) download(ctx context.Context, stored *note.StoredRevision, meta note.Meta, stat domain.FileStat, isAbsent bool) error {
	rev := stored.Revision
	plain, err := a.fetch(ctx, rev, meta)
	if errors.Is(err, share.ErrRateLimited) {
		a.progress.Hold(stored.Seq)
		return err
	}
	if note.IsBlobFailure(err) {
		a.progress.Hold(stored.Seq)
		return fmt.Errorf("download %s: %w", meta.Path, err)
	}
	if err != nil {
		return err
	}
	previous, isKnown := a.records.Get(rev.FileID)
	if err := a.write(ctx, meta.Path, plain, stat, isAbsent); err != nil {
		if errors.Is(err, host.ErrStale) || errors.Is(err, host.ErrAlreadyExists) {
			a.progress.AddConflict(meta.Path, stored.Seq)
			return nil
		}
		return err
	}
	a.records.Set(newPulledRecord(rev.FileID, meta.Path, meta.Hash, stored.ID))
	if err := a.deps.Records.WriteRecords(ctx, a.target.VaultID, a.records.List()); err != nil {
		return err
	}
	a.progress.AddApplied(meta.Path)
	return a.retire(ctx, previous, isKnown, meta.Path, stored.Seq)
}

func (a *Applier) write(ctx context.Context, path string, plain []byte, stat domain.FileStat, isAbsent bool) error {
	if isAbsent {
		return a.deps.Files.Create(ctx, path, plain)
	}
	_, err := a.deps.Files.Write(ctx, path, plain, stat)
	return err
}

func (a *Applier) fetch(ctx context.Context, rev *note.Revision, meta note.Meta) ([]byte, error) {
	blob, err := a.deps.Blobs.GetShareBlob(ctx, a.target.ShareRootID, rev.BlobID, checkedint.ClampUint64ToInt64(rev.BlobSize))
	if err != nil {
		return nil, err
	}
	return note.OpenStoredBlob(meta, rev.FileID, rev.BlobHash, blob, a.deps.Opener.Open)
}
