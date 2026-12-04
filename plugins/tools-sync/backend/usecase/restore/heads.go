package restore

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/serverheads"
)

func (u *RecoverVault) markMissingBlobs(ctx context.Context, remote []byte, found serverheads.Heads, records []transfer.FileRecord) error {
	var files []string
	var ids [][]byte
	for _, record := range records {
		head, isFound := found.ByFile[string(record.FileID)]
		if isFound && !head.IsDeleted && bytes.Equal(head.Rev, record.HeadRev) {
			files = append(files, string(record.FileID))
			ids = append(ids, found.Blobs[string(record.FileID)])
		}
	}
	for start := 0; start < len(ids); start += transfer.MaxBlobLocations {
		end := min(start+transfer.MaxBlobLocations, len(ids))
		missing, err := u.readMissingBlobs(ctx, remote, ids[start:end])
		if err != nil {
			return err
		}
		for i := start; i < end; i++ {
			if missing[string(ids[i])] {
				head := found.ByFile[files[i]]
				head.IsBlobMissing = true
				found.ByFile[files[i]] = head
			}
		}
	}
	return nil
}

func (u *RecoverVault) readMissingBlobs(ctx context.Context, remote []byte, ids [][]byte) (map[string]bool, error) {
	missing := map[string]bool{}
	downloads, err := u.blobs.GetBlobLocations(ctx, remote, ids)
	if gone, isGone := errors.AsType[transfer.LostBlobsError](err); isGone {
		for _, id := range gone.IDs {
			missing[string(id)] = true
		}
		return missing, nil
	}
	if err != nil {
		return nil, fmt.Errorf("check the bodies of the files: %w", err)
	}
	for _, download := range downloads {
		if !download.IsFound {
			missing[string(download.BlobID)] = true
		}
	}
	return missing, nil
}
