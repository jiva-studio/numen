// Package noteswire calls the notes use case with the messages of the note tools.
package noteswire

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/notes"
)

func CreateRelatedNote(ctx context.Context, u ports.RelatedNoteCreator, in api.RelatedNoteInput) (api.RelatedNoteOutput, error) {
	path, err := u.CreateRelatedNote(ctx, in.From, domain.LinkRole(in.Role), in.Title)
	return api.RelatedNoteOutput{Path: path}, err
}

func ReadNote(ctx context.Context, u *notes.UseCase, in api.NoteReadInput) (api.NoteReadOutput, error) {
	note, err := u.Read(ctx, in.Path)
	if err != nil {
		return api.NoteReadOutput{}, err
	}
	return api.NoteReadOutput{
		Path:        note.Path,
		Title:       note.Title,
		Text:        note.Text,
		Body:        note.Body,
		Fingerprint: note.Fingerprint,
		Frontmatter: note.Frontmatter,
	}, nil
}

func WriteNote(ctx context.Context, u *notes.UseCase, in api.NoteWriteInput) (api.NoteWriteOutput, error) {
	written, err := u.Write(ctx, in.Path, in.Text, in.Fingerprint)
	if err != nil {
		return api.NoteWriteOutput{}, err
	}
	return api.NoteWriteOutput{Path: written.Path, Fingerprint: written.Fingerprint, Bytes: written.Bytes}, nil
}

func ListHeadings(ctx context.Context, u *notes.UseCase, in api.NoteHeadingListInput) (api.NoteHeadingListOutput, error) {
	path, headings, err := u.ListHeadings(ctx, in.Path)
	if err != nil {
		return api.NoteHeadingListOutput{}, err
	}
	items := make([]api.HeadingItem, 0, len(headings))
	for _, heading := range headings {
		items = append(items, api.HeadingItem{Level: heading.Level, Text: heading.Text, Line: heading.Line, Start: heading.Start})
	}
	return api.NoteHeadingListOutput{Path: path, Headings: items}, nil
}

func SearchNotes(ctx context.Context, f *notes.Finder, in api.NoteSearchInput) (api.NoteSearchOutput, error) {
	matches, total, err := f.Search(ctx, in.Query, in.Limit)
	if err != nil {
		return api.NoteSearchOutput{}, err
	}
	var out []api.SearchMatch
	if matches != nil {
		out = make([]api.SearchMatch, 0, len(matches))
	}
	for _, match := range matches {
		out = append(out, api.SearchMatch{Path: match.Path, Title: match.Title, Snippet: match.Snippet, Line: match.Line, Score: match.Score})
	}
	return api.NoteSearchOutput{Query: in.Query, Matches: out, Total: total}, nil
}

func ListNotes(ctx context.Context, f *notes.Finder, in api.NoteListInput) (api.NoteListOutput, error) {
	page, err := f.List(ctx, in.Folder, in.Limit, in.Offset)
	if err != nil {
		return api.NoteListOutput{}, err
	}
	entries := make([]api.NoteEntry, 0, len(page.Notes))
	for _, note := range page.Notes {
		entries = append(entries, api.NoteEntry{Path: note.Path, Title: note.Title})
	}
	return api.NoteListOutput{Notes: entries, Total: page.Total, NextOffset: page.NextOffset}, nil
}

func ListTitles(ctx context.Context, f *notes.Finder, in api.NoteTitleListInput) (api.NoteTitleListOutput, error) {
	found, missing, err := f.ListTitles(ctx, in.Paths)
	if err != nil {
		return api.NoteTitleListOutput{}, err
	}
	out := api.NoteTitleListOutput{Notes: make([]api.NoteTitle, 0, len(found)), MissingPaths: missing}
	for _, note := range found {
		out.Notes = append(out.Notes, api.NoteTitle{Path: note.Path, Title: note.Title, ID: note.ID})
	}
	return out, nil
}

func ResolveName(ctx context.Context, f *notes.Finder, in api.NoteResolveInput) (api.NoteResolveOutput, error) {
	paths, err := f.ResolveName(ctx, in.Name)
	if err != nil {
		return api.NoteResolveOutput{}, err
	}
	return api.NoteResolveOutput{Paths: paths}, nil
}
