package hostvault

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/naming"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
)

// NoteChanges has the use cases that rename, move and remove the notes of a vault, repairing the
// links that stop resolving.
type NoteChanges struct {
	Rename        note.ReportedRename
	Move          note.ReportedMove
	Remove        note.ReportedRemoveNote
	Links         note.EditLinks
	AddLinks      note.AddLinks
	CreateRelated note.CreateInRelation
}

// Arranger has the use cases that change the notes of a vault and that run the checks of a vault.
type Arranger struct {
	Notes          NoteChanges
	Window         NoteChanges
	GetWindowVault func() (domain.Vault, bool)
	Checks         *vaults.GetProblems
	Problems       *vaults.ListParseProblems
	Frontmatter    note.WriteFrontmatter

	session sessionAccess
}

func (a Arranger) getChanges(v domain.Vault) NoteChanges {
	if a.GetWindowVault == nil {
		return a.Notes
	}
	if current, isShowing := a.GetWindowVault(); !isShowing || current.ID != v.ID {
		return a.Notes
	}
	return a.Window
}

func (a Arranger) CreateRelatedNote(ctx context.Context, input domain.NewRelatedNote) (string, error) {
	v, err := a.session.open()
	if err != nil {
		return "", err
	}
	created, err := a.getChanges(v).CreateRelated.Execute(ctx, v, input)
	a.session.ReportWrites(v.ID, err)
	if created.Path != "" {
		return created.Path, nil
	}
	return "", err
}

func (a Arranger) RenameNote(ctx context.Context, path, title string) (plugin.NoteRename, error) {
	v, err := a.session.open()
	if err != nil {
		return plugin.NoteRename{}, err
	}
	rename, err := a.getChanges(v).Rename.Execute(ctx, v, path, title)
	return plugin.NoteRename{Path: rename.Path, IsFilenamed: rename.By == naming.ByFilename, Move: rename.Moved}, err
}

func (a Arranger) MoveNote(ctx context.Context, from, to string) (domain.MoveResult, error) {
	v, err := a.session.open()
	if err != nil {
		return domain.MoveResult{From: from, To: to}, err
	}
	return a.getChanges(v).Move.Execute(ctx, v, from, to)
}

func (a Arranger) RemoveNote(ctx context.Context, path string) (string, []string, error) {
	v, err := a.session.open()
	if err != nil {
		return "", nil, err
	}
	removal, err := a.getChanges(v).Remove.Execute(ctx, v, path, false)
	return removal.Trashed, removal.Dangling, err
}

func (a Arranger) GetProblems(ctx context.Context, checks []domain.Check) ([]domain.Check, []domain.VaultProblem, error) {
	v, err := a.session.open()
	if err != nil {
		return nil, nil, err
	}
	if a.Checks == nil {
		return nil, nil, fmt.Errorf("the checks of %s cannot run: %w", v.Name, domain.ErrUnavailable)
	}
	report, err := a.Checks.Execute(ctx, v, checks...)
	return report.Ran, report.Found, err
}
func (a Arranger) AddLinks(ctx context.Context, additions []plugin.LinkAddition) ([]plugin.LinkResult, error) {
	v, err := a.session.open()
	if err != nil {
		return nil, err
	}
	in := make([]note.LinkAddition, len(additions))
	for i, one := range additions {
		in[i] = note.LinkAddition{From: one.From, FileStat: one.Baseline, Link: one.Link}
	}
	added, err := a.getChanges(v).AddLinks.Execute(ctx, v, in)
	if err != nil {
		return nil, err
	}
	outcomes := make([]error, len(added))
	for i, one := range added {
		outcomes[i] = one.Err
	}
	a.session.ReportWrites(v.ID, outcomes...)
	return added, nil
}

func (a Arranger) UpdateLinks(
	ctx context.Context, from string, to domain.Address, change domain.Link, baseline domain.FileStat,
) (domain.FileStat, error) {
	v, err := a.session.open()
	if err != nil {
		return domain.FileStat{}, err
	}
	stat, err := a.getChanges(v).Links.Update(ctx, v, from, to, change, baseline)
	a.session.ReportWrites(v.ID, err)
	return stat, err
}

func (a Arranger) RemoveLinks(
	ctx context.Context, from string, to domain.Address, role domain.LinkRole, baseline domain.FileStat,
) (domain.FileStat, error) {
	v, err := a.session.open()
	if err != nil {
		return domain.FileStat{}, err
	}
	stat, err := a.getChanges(v).Links.RemoveTargetLinks(ctx, v, from, to, role, baseline)
	a.session.ReportWrites(v.ID, err)
	return stat, err
}

// ListParseProblems returns the notes of the vault that could not be read.
func (a Arranger) ListParseProblems(ctx context.Context) ([]domain.VaultProblem, error) {
	v, err := a.session.open()
	if err != nil || a.Problems == nil {
		return nil, err
	}
	return a.Problems.Execute(ctx, v)
}

// LinkEditor is the Arranger that also writes the frontmatter keys of the notes.
type LinkEditor struct{ Arranger }

// WriteFrontmatter writes the keys of the notes through the use case of the vault the call works on.
func (a LinkEditor) WriteFrontmatter(ctx context.Context, writes []plugin.FrontmatterWrite) ([]plugin.FrontmatterResult, error) {
	v, err := a.session.open()
	if err != nil {
		return nil, err
	}
	in := make([]note.FrontmatterWrite, len(writes))
	for i, one := range writes {
		in[i] = note.FrontmatterWrite{Path: one.Path, FileStat: one.Baseline, Values: one.Values}
	}
	written, err := a.Frontmatter.Execute(ctx, v, in)
	if err != nil {
		return nil, err
	}
	outcomes := make([]error, len(written))
	for i, one := range written {
		outcomes[i] = one.Err
	}
	a.session.ReportWrites(v.ID, outcomes...)
	return written, nil
}
