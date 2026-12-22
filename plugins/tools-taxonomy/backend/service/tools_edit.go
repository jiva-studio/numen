package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/edittags"
)

// TagChange is the tags to add to one note, with the fingerprint note_read returned for it.
type TagChange struct {
	Path        string   `json:"path" jsonschema:"path of the note"`
	Fingerprint string   `json:"fingerprint" jsonschema:"the fingerprint note_read returned for the note"`
	Tags        []string `json:"tags" jsonschema:"the tags to add; a tag nests under another with a slash, as Projects/Web"`
}

type TagAddInput struct {
	Notes []TagChange `json:"notes" jsonschema:"the notes and the tags to add to each, at most 50"`
}

// TagNoteResult is the outcome for one note: its tags after the call and its fingerprint, or the error that left
// it unchanged.
type TagNoteResult struct {
	Path        string   `json:"path" jsonschema:"path of the note"`
	Tags        []string `json:"tags,omitempty" jsonschema:"the tags of the note after the call; absent when the note was not written"`
	Fingerprint string   `json:"fingerprint,omitempty" jsonschema:"fingerprint of the note after the write, for its next write; absent when the note was not written"`
	Error       string   `json:"error,omitempty" jsonschema:"why the note was not written"`
}

type TagAddOutput struct {
	Results []TagNoteResult `json:"results" jsonschema:"one entry per note, in the order given"`
}

type TagRemoveInput struct {
	Path        string   `json:"path" jsonschema:"path of the note"`
	Fingerprint string   `json:"fingerprint" jsonschema:"the fingerprint note_read returned for the note"`
	Tags        []string `json:"tags" jsonschema:"the tags to remove, each written as the note has it or in another case"`
}

type TagRemoveOutput struct {
	Path        string   `json:"path" jsonschema:"path of the note"`
	Tags        []string `json:"tags" jsonschema:"the tags of the note after the call"`
	Fingerprint string   `json:"fingerprint" jsonschema:"fingerprint of the note after the write, for its next write"`
}

func registerTagAdd(registry *tools.Registry, editor *edittags.UseCase) error {
	return tools.Add(registry, tools.Spec{
		Name:  "tag_add",
		Title: "Add tags",
		Description: "Add tags to up to 50 notes, in the frontmatter key tags of each note. A tag nests under another with " +
			"a slash, as Projects/Web under Projects; a tag the note has, compared without case, is not added again. " +
			"Each note needs the fingerprint note_read returned for it; with a stale fingerprint the note is unchanged. " +
			"Each note gets its own result, and a note that fails does not stop the others.",
		Effect:       tools.ReadWrite,
		Instructions: nil,
		Requires:     nil,
	}, func(ctx context.Context, in TagAddInput) (TagAddOutput, error) {
		vault := domain.VaultID(tools.GetVault(ctx))
		if vault == "" {
			return TagAddOutput{}, errNoVault
		}
		changes := make([]edittags.Change, len(in.Notes))
		for i, one := range in.Notes {
			changes[i] = edittags.Change{Path: one.Path, Fingerprint: one.Fingerprint, Tags: one.Tags}
		}
		results, err := editor.Add(ctx, vault, changes)
		if err != nil {
			return TagAddOutput{}, err
		}
		out := TagAddOutput{Results: make([]TagNoteResult, len(results))}
		for i, one := range results {
			out.Results[i] = TagNoteResult{Path: one.Path, Tags: one.Tags, Fingerprint: one.Fingerprint, Error: ""}
			if one.Err != nil {
				out.Results[i].Error = one.Err.Error()
			}
		}
		return out, nil
	})
}

func registerTagRemove(registry *tools.Registry, editor *edittags.UseCase) error {
	return tools.Add(registry, tools.Spec{
		Name:  "tag_remove",
		Title: "Remove tags",
		Description: "Remove tags from the frontmatter key tags of one note; the key is removed with its last tag. Tags are " +
			"compared without case, and a tag nested under a removed tag, as Projects/Web under Projects, stays. A tag " +
			"the note does not have is an error and the note is unchanged. Needs the fingerprint note_read returned for " +
			"the note; a stale one is rejected.",
		Effect:       tools.ReadWrite,
		Instructions: nil,
		Requires:     nil,
	}, func(ctx context.Context, in TagRemoveInput) (TagRemoveOutput, error) {
		vault := domain.VaultID(tools.GetVault(ctx))
		if vault == "" {
			return TagRemoveOutput{}, errNoVault
		}
		result, err := editor.Remove(ctx, vault, edittags.Change{Path: in.Path, Fingerprint: in.Fingerprint, Tags: in.Tags})
		if err != nil {
			return TagRemoveOutput{}, err
		}
		left := result.Tags
		if left == nil {
			left = []string{}
		}
		return TagRemoveOutput{Path: result.Path, Tags: left, Fingerprint: result.Fingerprint}, nil
	})
}
