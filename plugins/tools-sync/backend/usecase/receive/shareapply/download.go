package shareapply

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func (a *Applier) download(ctx context.Context, stored *note.StoredRevision, meta note.Meta, stat domain.FileStat, isAbsent bool) error {
	rev := stored.Revision
	plain, err := a.fetch(ctx, rev, meta)
	if limited, isLimited := errors.AsType[share.RateLimitedError](err); isLimited {
		a.state.Hold(stored.Seq)
		return fmt.Errorf("%w: retry after %s", ErrRateLimited, limited.RetryAfter)
	}
	if err != nil {
		return err
	}
	previous, isKnown := a.state.GetRecord(rev.FileID)
	if err := a.write(ctx, meta.Path, plain, stat, isAbsent); err != nil {
		if errors.Is(err, host.ErrStale) || errors.Is(err, host.ErrAlreadyExists) {
			a.state.AddConflict(meta.Path, stored.Seq)
			return nil
		}
		return err
	}
	a.state.SetRecord(newPulledRecord(rev.FileID, meta.Path, meta.Hash, stored.ID))
	if err := a.deps.Records.WriteRecords(ctx, a.target.VaultID, a.state.ListRecords()); err != nil {
		return err
	}
	a.state.AddApplied(meta.Path)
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
	blob, err := a.deps.Blobs.GetShareBlob(ctx, a.target.ShareRootID, rev.BlobID)
	if err != nil {
		return nil, err
	}
	return note.OpenStoredBlob(meta, rev.FileID, rev.BlobHash, blob, a.deps.Opener.Open)
}
