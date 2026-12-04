package pull

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

func (r *run) applyMove(ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, localAtNew string, newStat domain.FileStat) (bool, error) {
	if localAtNew == meta.Hash {
		return true, r.adopt(ctx, stored, meta, record, true)
	}
	oldHash, oldStat, isListed, err := r.readLocal(ctx, record.Path)
	if errors.Is(err, host.ErrNotANote) {
		return false, nil
	}
	if err != nil || oldHash == "" {
		return false, err
	}
	if localAtNew != "" {
		return true, r.resolveTaken(ctx, stored, meta, localAtNew, newStat, moveSource{record: record, stat: oldStat})
	}
	if _, err := r.moves.MoveFile(ctx, record.Path, meta.Path, getBaseline(oldStat, isListed)); err != nil {
		if errors.Is(err, host.ErrStale) || errors.Is(err, host.ErrAlreadyExists) {
			r.addConflict(meta.Path, stored.Seq)
			return true, nil
		}
		return true, err
	}
	r.result.Applied = append(r.result.Applied, meta.Path)
	return true, r.adopt(ctx, stored, meta, record, true)
}

func (r *run) resolveTaken(ctx context.Context, stored *note.StoredRevision, meta note.Meta, local string, stat domain.FileStat, from moveSource) error {
	if err := r.resolve(ctx, stored, meta, local, stat); err != nil {
		return err
	}
	if moved, isKnown := r.getRecord(from.record.FileID); !isKnown || moved.Path != meta.Path || from.stat.Hash != from.record.BaseHash {
		return nil
	}
	_, err := r.moves.RemoveFile(ctx, from.record.Path, &from.stat)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrStale) {
		return nil
	}
	return err
}

type moveSource struct {
	record transfer.FileRecord
	stat   domain.FileStat
}

type folderMove struct{ from, to string }

func (r *run) applyFolderMoves(ctx context.Context, page []*note.StoredRevision) error {
	groups := map[folderMove][]transfer.FileRecord{}
	for _, stored := range getLastRevisions(page) {
		meta, checkErr := r.check(stored)
		if checkErr != nil {
			continue
		}
		record, isKnown := r.getRecord(stored.Revision.FileID)
		if !isKnown || stored.Revision.IsDeleted || record.Path == meta.Path ||
			!isMetadataOnly(stored.Revision, record, meta) || r.isRegressed(stored.Revision, record, true) {
			continue
		}
		group := getFolderMove(record.Path, meta.Path)
		groups[group] = append(groups[group], record)
	}
	for group, moved := range groups {
		if err := r.moveFolder(ctx, group, moved); err != nil {
			return err
		}
	}
	return nil
}

func getLastRevisions(page []*note.StoredRevision) []*note.StoredRevision {
	last := map[string]int{}
	for i, stored := range page {
		if stored != nil && stored.Revision != nil {
			last[string(stored.Revision.FileID)] = i
		}
	}
	revisions := make([]*note.StoredRevision, 0, len(last))
	for i, stored := range page {
		if stored != nil && stored.Revision != nil && last[string(stored.Revision.FileID)] == i {
			revisions = append(revisions, stored)
		}
	}
	return revisions
}

func getFolderMove(from, to string) folderMove {
	a, b := strings.Split(from, "/"), strings.Split(to, "/")
	for len(a) > 1 && len(b) > 1 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	return folderMove{from: path.Join(a...), to: path.Join(b...)}
}

func (r *run) moveFolder(ctx context.Context, group folderMove, moved []transfer.FileRecord) error {
	if len(moved) < 2 || len(moved) != r.countInFolder(group.from) {
		return nil
	}
	if isPresent, err := r.hasAllLocal(ctx, moved); !isPresent || err != nil {
		return err
	}
	if _, err := r.moves.MoveFile(ctx, group.from, group.to, nil); err != nil {
		if errors.Is(err, host.ErrAlreadyExists) || errors.Is(err, host.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, record := range moved {
		r.result.Applied = append(r.result.Applied, path.Join(group.to, strings.TrimPrefix(record.Path, group.from+"/")))
	}
	r.records = slices.Clone(r.records)
	for i, record := range r.records {
		if rest, isUnder := strings.CutPrefix(record.Path, group.from+"/"); isUnder {
			r.records[i].Path = path.Join(group.to, rest)
		}
	}
	return nil
}

func (r *run) countInFolder(folder string) int {
	count := 0
	for _, record := range r.records {
		if strings.HasPrefix(record.Path, folder+"/") {
			count++
		}
	}
	return count
}

func (r *run) hasAllLocal(ctx context.Context, moved []transfer.FileRecord) (bool, error) {
	for _, record := range moved {
		hash, _, _, err := r.readLocal(ctx, record.Path)
		if errors.Is(err, host.ErrNotANote) {
			return false, nil
		}
		if err != nil || hash == "" {
			return false, err
		}
	}
	return true, nil
}
