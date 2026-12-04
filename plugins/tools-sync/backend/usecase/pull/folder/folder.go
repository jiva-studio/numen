// Package folder applies the files of a page that all moved out of one folder as one move of the folder.
package folder

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// Verifier opens the metadata of a revision and checks its signature and its path.
type Verifier interface {
	Check(stored *note.StoredRevision) (note.Meta, error)
}

// Detector tells the revisions a pull must not apply.
type Detector interface {
	IsRegressed(rev *note.Revision, record transfer.FileRecord, isKnown bool) bool
}

// Files reads and moves the files of the vault.
type Files interface {
	Read(ctx context.Context, filePath string) (hash string, stat domain.FileStat, isListed bool, err error)
	Move(ctx context.Context, from, to string, baseline *domain.FileStat) error
}

// Parts are the pieces of one pull the folders are moved with.
type Parts struct {
	Verifier Verifier
	Detector Detector
	Files    Files
	Table    *transfer.Table
	Progress *restore.Progress
}

// Mover moves the folders of one pull.
type Mover struct {
	parts Parts
}

// New returns the mover of the folders of one pull.
func New(parts Parts) *Mover {
	return &Mover{parts: parts}
}

type move struct{ from, to string }

// Apply moves each folder whose tracked files the page all moves to one other folder, with their content kept.
func (m *Mover) Apply(ctx context.Context, page []*note.StoredRevision) error {
	groups := map[move][]transfer.FileRecord{}
	for _, stored := range getLastRevisions(page) {
		meta, checkErr := m.parts.Verifier.Check(stored)
		if checkErr != nil {
			continue
		}
		record, isKnown := m.parts.Table.Get(stored.Revision.FileID)
		if !isKnown || stored.Revision.IsDeleted || record.Path == meta.Path ||
			!transfer.IsMetadataOnly(record, stored.Revision.BlobID, meta.Hash) || m.parts.Detector.IsRegressed(stored.Revision, record, true) {
			continue
		}
		group := getMove(record.Path, meta.Path)
		groups[group] = append(groups[group], record)
	}
	for group, moved := range groups {
		if err := m.moveFolder(ctx, group, moved); err != nil {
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

func getMove(from, to string) move {
	a, b := strings.Split(from, "/"), strings.Split(to, "/")
	for len(a) > 1 && len(b) > 1 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	return move{from: path.Join(a...), to: path.Join(b...)}
}

func (m *Mover) moveFolder(ctx context.Context, group move, moved []transfer.FileRecord) error {
	if len(moved) < 2 || len(moved) != m.parts.Table.CountInFolder(group.from) {
		return nil
	}
	if isPresent, err := m.hasAllLocal(ctx, moved); !isPresent || err != nil {
		return err
	}
	if err := m.parts.Files.Move(ctx, group.from, group.to, nil); err != nil {
		if errors.Is(err, host.ErrAlreadyExists) || errors.Is(err, host.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, record := range moved {
		m.parts.Progress.AddApplied(path.Join(group.to, strings.TrimPrefix(record.Path, group.from+"/")))
	}
	m.parts.Table.MoveFolder(group.from, group.to)
	return nil
}

func (m *Mover) hasAllLocal(ctx context.Context, moved []transfer.FileRecord) (bool, error) {
	for _, record := range moved {
		hash, _, _, err := m.parts.Files.Read(ctx, record.Path)
		if errors.Is(err, host.ErrNotANote) {
			return false, nil
		}
		if err != nil || hash == "" {
			return false, err
		}
	}
	return true, nil
}
