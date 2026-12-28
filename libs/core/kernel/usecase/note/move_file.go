package note

import (
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// MoveFile files anything the vault holds somewhere else inside it: one file of any
// kind, or a folder with everything under it. Renaming is a move within one folder.
// Every note that traveled is filed where it now is, and a link that stopped
// reaching one is written again by its name. A note given a different name
// inside its own folder is called by that name, where a title and a filename are one name.
type MoveFile struct {
	notes     Move
	queries   MovedFiles
	admission vaultport.WriteAdmission
}

// NewMoveFile is what files anything the vault holds somewhere else: the Move
// every note that traveled settles through, which also holds the vault the path
// is moved within, the links that pointed at what traveled and where the index
// files them, what the index holds about the files under the path, and the
// admission of a write.
func NewMoveFile(notes Move, queries SourcesUnder, admission vaultport.WriteAdmission) MoveFile {
	return MoveFile{notes: notes, queries: movedFiles{sources: queries, absent: nil}, admission: admission}
}

// Execute moves the file or folder from from to to, repairs what pointed at the
// notes under it, and reports whether the index did not follow.
//
// A folder is one rename, so its contents arrive whole or keep their position.
// A link repair that fails afterwards leaves that link broken and visible as a
// problem.
func (u MoveFile) Execute(ctx context.Context, v domain.Vault, from, to string) (domain.MoveResult, bool, error) {
	return u.execute(ctx, v, from, to, "")
}

// ExecuteIfUnchanged moves the file from from to to as Execute does, when its hash under the write lock is hash, and
// returns edit.ErrStale otherwise. An empty hash moves whatever is there, a folder included.
func (u MoveFile) ExecuteIfUnchanged(ctx context.Context, v domain.Vault, from, to, hash string) (domain.MoveResult, bool, error) {
	return u.execute(ctx, v, from, to, hash)
}

func (u MoveFile) execute(ctx context.Context, v domain.Vault, from, to, hash string) (domain.MoveResult, bool, error) {
	if err := vaultdomain.CheckWrite(ctx, v); err != nil {
		return domain.MoveResult{From: from, To: to}, false, err
	}
	release, err := u.admission.Begin()
	if err != nil {
		return domain.MoveResult{}, false, err
	}
	defer release()
	moved, err := u.move(ctx, v, domain.MoveResult{From: from, To: to}, hash)
	if isIndexOutdated(err) {
		return moved, true, nil
	}
	return moved, false, err
}

func (u MoveFile) moveAlias(ctx context.Context, v domain.Vault, from, to, hash string) (int, error) {
	if err := vaultdomain.CheckWrite(ctx, v); err != nil {
		return 0, err
	}
	release, err := u.admission.Begin()
	if err != nil {
		return 0, err
	}
	defer release()
	moved, err := u.moveAliasFile(ctx, v, from, to, hash)
	if !moved {
		return 0, err
	}
	if isIndexOutdated(err) {
		err = nil
	}
	return 1, err
}

func (u MoveFile) moveAliasFile(ctx context.Context, v domain.Vault, from, to, hash string) (bool, error) {
	release, err := u.notes.writers.LockMove(ctx, v)
	if err != nil {
		return false, err
	}
	defer release()
	mover, err := u.notes.writers.OpenFileMover(v)
	if err != nil {
		return false, err
	}
	if err := mover.MoveFileWithHash(ctx, from, to, hash, true); err != nil {
		return false, err
	}
	target := pathpkg.Join(pathpkg.Dir(from), pathpkg.Base(to))
	if target == from {
		return true, nil
	}
	if err := u.notes.sources.MoveSources(ctx, v.ID, from, target); err != nil {
		return true, err
	}
	return true, u.notes.drawing(ctx, v, domain.Move{From: from, To: target})
}

func (u MoveFile) move(ctx context.Context, v domain.Vault, res domain.MoveResult, hash string) (domain.MoveResult, error) {
	from, to := res.From, res.To
	if from == to {
		return res, nil
	}

	traveling, err := u.queries.GetSourcesUnder(ctx, v.ID, from)
	if err != nil {
		return res, err
	}
	if err := checkRenamedNotes(traveling, from, to); err != nil {
		return res, err
	}

	// Queried before the move, because afterwards nothing points at the old paths.
	pointing, err := u.getBacklinksByPath(ctx, v, traveling)
	if err != nil {
		return res, err
	}

	if err := u.moveFilesAndSources(ctx, v, &res, hash); err != nil {
		return res, err
	}

	// sent, and every view of the note must be notified wherever the note's own name
	// ended up.
	var called error
	if isRename(traveling, from, to) {
		called = u.notes.WriteFilenameAsTitle(ctx, v, to)
	}

	rewritten, err := u.rewriteNoteLinks(ctx, v, from, to, traveling, pointing)
	res.Repaired = append(res.Repaired, rewritten.Repaired...)
	res.Dangling = append(res.Dangling, rewritten.Dangling...)
	if err := errors.Join(err, u.tellPathMove(ctx, v, from, to, traveling)); err != nil {
		return res, err
	}
	return res, called
}

func (u MoveFile) tellPathMove(ctx context.Context, v domain.Vault, from, to string, traveling []domain.FileStat) error {
	isNote := slices.ContainsFunc(traveling, func(one domain.FileStat) bool {
		return one.Path == from && one.Kind == domain.KindNote
	})
	if isNote {
		// RepairLinks has reported each note.
		return nil
	}
	if err := u.notes.drawing(ctx, v, domain.Move{From: from, To: to}); err != nil {
		return fmt.Errorf("the window cannot show the move of %s to %s: %w", from, to, err)
	}
	return nil
}

func (u MoveFile) moveFilesAndSources(ctx context.Context, v domain.Vault, res *domain.MoveResult, hash string) error {
	release, err := u.notes.writers.LockMove(ctx, v)
	if err != nil {
		return err
	}
	defer release()
	if err := u.moveFiles(ctx, v, res.From, res.To, hash); err != nil {
		return err
	}
	res.IsMoved = true
	// Notes and books are filed under their new paths in one write, and what was
	// derived from each of them moves with it.
	return u.notes.sources.MoveSources(ctx, v.ID, res.From, res.To)
}

func (u MoveFile) moveFiles(ctx context.Context, v domain.Vault, from, to, hash string) error {
	mover, err := u.notes.writers.OpenFileMover(v)
	if err != nil {
		return err
	}
	// Only the core reports a path as holding nothing: the writer returns the same
	// error for a vault it cannot reach at all.
	if hash != "" {
		return mover.MoveFileWithHash(ctx, from, to, hash, false)
	}
	moveErr := mover.Move(ctx, from, to)
	if moveErr != nil && !errors.Is(moveErr, edit.ErrNotExist) {
		return moveErr
	}
	listed, err := u.queries.MoveAbsent(ctx, v, from, to)
	if err != nil {
		return err
	}
	if moveErr != nil && listed == 0 {
		return edit.ErrNoNote
	}
	return nil
}

func (u MoveFile) getBacklinksByPath(
	ctx context.Context, v domain.Vault, sources []domain.FileStat,
) (map[string][]domain.ResolvedLink, error) {
	linksBySource := make(map[string][]domain.ResolvedLink, len(sources))
	for _, source := range sources {
		if source.Kind != domain.KindNote {
			continue
		}
		links, err := u.notes.links.ListBacklinks(ctx, v.ID, source.Path)
		if err != nil {
			return nil, err
		}
		linksBySource[source.Path] = links
	}
	return linksBySource, nil
}

func (u MoveFile) rewriteNoteLinks(
	ctx context.Context,
	v domain.Vault,
	from, to string,
	sources []domain.FileStat,
	pointing map[string][]domain.ResolvedLink,
) (domain.MoveResult, error) {
	var res domain.MoveResult
	for _, source := range sources {
		if source.Kind != domain.KindNote {
			continue
		}
		resolved, err := u.notes.RepairLinks(ctx, v, source.Path, getMovedPath(from, to, source.Path), pointing[source.Path])
		res.Repaired = append(res.Repaired, resolved.Repaired...)
		res.Dangling = append(res.Dangling, resolved.Dangling...)
		if err != nil {
			return res, err
		}
	}
	return res, nil
}

func isRename(traveling []domain.FileStat, from, to string) bool {
	if pathpkg.Dir(from) != pathpkg.Dir(to) || pathpkg.Ext(from) != pathpkg.Ext(to) {
		return false
	}
	return len(traveling) == 1 &&
		traveling[0].Path == from && traveling[0].Kind == domain.KindNote
}

func getMovedPath(from, to, path string) string {
	return to + path[len(from):]
}

func checkRenamedNotes(traveling []domain.FileStat, from, to string) error {
	for _, source := range traveling {
		moved := getMovedPath(from, to, source.Path)
		if source.Kind != domain.KindNote || domain.GetBasename(moved) == domain.GetBasename(source.Path) {
			continue
		}
		if err := domain.CheckNoteName(moved); err != nil {
			return err
		}
	}
	return nil
}
