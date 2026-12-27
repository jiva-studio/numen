package testsupport

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Call is one call the plugin made: the name of the method and its arguments after the context.
type Call []any

// Arranger is the host as it moves, connects and checks the notes of one vault. It returns the answers set, or Err
// from every call that changes or checks notes, and records those calls in Calls.
type Arranger struct {
	Links       []domain.ResolvedLink
	Backlinks   []domain.ResolvedLink
	LinkResults []host.LinkResult
	RelatedPath string
	Rename      host.NoteRename
	Moves       []host.NoteMove
	Removals    []host.NoteRemoval
	Problems    host.VaultProblems
	Err         error
	Calls       []Call
}

func (a *Arranger) record(ctx context.Context, call ...any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.Calls = append(a.Calls, call)
	return a.Err
}

func (a *Arranger) ListLinks(ctx context.Context, _ string) ([]domain.ResolvedLink, error) {
	return a.Links, ctx.Err()
}

func (a *Arranger) ListBacklinks(ctx context.Context, _ string) ([]domain.ResolvedLink, error) {
	return a.Backlinks, ctx.Err()
}

func (a *Arranger) CreateRelatedNote(ctx context.Context, from string, role domain.LinkRole, title string) (string, error) {
	return a.RelatedPath, a.record(ctx, "CreateRelatedNote", from, role, title)
}

func (a *Arranger) RenameNote(ctx context.Context, path, title string) (host.NoteRename, error) {
	return a.Rename, a.record(ctx, "RenameNote", path, title)
}

func (a *Arranger) MoveNotes(ctx context.Context, paths []string, folder string) ([]host.NoteMove, error) {
	return a.Moves, a.record(ctx, "MoveNotes", paths, folder)
}

func (a *Arranger) RemoveNotes(ctx context.Context, paths []string) ([]host.NoteRemoval, error) {
	return a.Removals, a.record(ctx, "RemoveNotes", paths)
}

func (a *Arranger) GetProblems(ctx context.Context, checks []string) (host.VaultProblems, error) {
	return a.Problems, a.record(ctx, "GetProblems", checks)
}

func (a *Arranger) AddLinks(ctx context.Context, additions []host.LinkAddition) ([]host.LinkResult, error) {
	return a.LinkResults, a.record(ctx, "AddLinks", additions)
}

func (a *Arranger) UpdateLinks(
	ctx context.Context, from string, to domain.Address, change domain.Link, baseline domain.FileStat,
) (domain.FileStat, error) {
	return domain.FileStat{}, a.record(ctx, "UpdateLinks", from, to, change, baseline)
}

func (a *Arranger) RemoveLinks(
	ctx context.Context, from string, to domain.Address, role domain.LinkRole, baseline domain.FileStat,
) (domain.FileStat, error) {
	return domain.FileStat{}, a.record(ctx, "RemoveLinks", from, to, role, baseline)
}
