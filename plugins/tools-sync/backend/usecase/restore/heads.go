package restore

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

var errEpochMoved = errors.New("the sync server announced another restore while its notes were read")

// heads is the heads of the files of a vault as the server holds them, and the epoch id it answered with.
type heads struct {
	byFile  map[string]domain.Head
	blobs   map[string][]byte
	epochID []byte
}

// headReader reads the heads of the files of a vault from the pages of the server.
type headReader struct {
	identity  ports.Identity
	chain     ports.Chain
	revisions ports.RevisionReader
	format    note.RevisionFormat
}

func (u *RecoverVault) readHeads(ctx context.Context, vault transfer.Vault) (heads, error) {
	return headReader{identity: u.deps.Identity, chain: u.deps.Chain, revisions: u.deps.Revisions, format: u.deps.RevisionFormat}.read(ctx, vault)
}

func (r headReader) read(ctx context.Context, vault transfer.Vault) (heads, error) {
	authors, err := getAuthors(ctx, r.identity, r.chain)
	if err != nil {
		return heads{}, err
	}
	remote := vault.ID
	found := heads{byFile: map[string]domain.Head{}, blobs: map[string][]byte{}, epochID: nil}
	var since uint64
	for pages, isFirst := 1, true; ; pages, isFirst = pages+1, false {
		page, err := r.revisions.GetPage(ctx, remote, since, 0)
		if err != nil {
			return heads{}, err
		}
		if isFirst {
			found.epochID = page.RestoreEpochID
		} else if !bytes.Equal(found.epochID, page.RestoreEpochID) {
			return heads{}, errEpochMoved
		}
		found.add(vault, authors, page.Changes, r.format)
		if err := r.format.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return heads{}, err
		}
		since = page.NextSeq
		if !page.HasMore {
			return found, nil
		}
	}
}

func (h heads) add(vault transfer.Vault, authors trust.Authors, changes []*note.StoredRevision, format note.RevisionFormat) {
	for _, stored := range changes {
		if note.CheckStoredRevision(stored, vault.ID, authors.IsTrusted, format) != nil {
			delete(h.byFile, string(stored.GetFileID()))
			delete(h.blobs, string(stored.GetFileID()))
			continue
		}
		rev := stored.Revision
		head := domain.Head{
			FileID: rev.FileID, Rev: stored.ID, ParentRev: rev.ParentID, Version: rev.FileVersion, Hash: "", Path: "",
			IsDeleted: rev.IsDeleted, IsBlobMissing: false,
		}
		if key, isKnown := vault.GetKey(rev.Epoch); isKnown && !rev.IsDeleted {
			if meta, err := note.OpenStoredRevision(key, stored, vault.ID, authors.IsTrusted, format); err == nil {
				head.Hash, head.Path = meta.Hash, meta.Path
			}
		}
		h.byFile[string(rev.FileID)] = head
		if !rev.IsDeleted {
			h.blobs[string(rev.FileID)] = rev.BlobID
		}
	}
}

func getAuthors(ctx context.Context, device ports.Identity, chain ports.Chain) (trust.Authors, error) {
	own, err := device.GetPublicIdentity(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	stored, err := chain.GetAccountChain(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	return trust.NewAuthors(own.Chain, stored)
}

func (u *RecoverVault) markMissingBlobs(ctx context.Context, remote []byte, found heads, records []transfer.FileRecord) error {
	var files []string
	var ids [][]byte
	for _, record := range records {
		head, isFound := found.byFile[string(record.FileID)]
		if isFound && !head.IsDeleted && bytes.Equal(head.Rev, record.HeadRev) {
			files = append(files, string(record.FileID))
			ids = append(ids, found.blobs[string(record.FileID)])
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
				head := found.byFile[files[i]]
				head.IsBlobMissing = true
				found.byFile[files[i]] = head
			}
		}
	}
	return nil
}

func (u *RecoverVault) readMissingBlobs(ctx context.Context, remote []byte, ids [][]byte) (map[string]bool, error) {
	missing := map[string]bool{}
	downloads, err := u.deps.Blobs.GetBlobLocations(ctx, remote, ids)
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
