package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/edittags"
)

type TagRenameInput struct {
	From string `json:"from" jsonschema:"the tag to rename, in any case"`
	To   string `json:"to" jsonschema:"the new name of the tag, spelled as the notes will have it; a tag nests under another with a slash, as Projects/Web"`
}

// TagRenameFailure is a note that kept its tags and the reason.
type TagRenameFailure struct {
	Path  string `json:"path" jsonschema:"path of the note"`
	Error string `json:"error" jsonschema:"why the note was not written"`
}

type TagRenameOutput struct {
	ChangedCount int                `json:"changedCount" jsonschema:"the number of notes changed"`
	IsMerged     bool               `json:"isMerged" jsonschema:"whether the vault had the new name as another tag before the call, so the two tags are now one"`
	Failures     []TagRenameFailure `json:"failures" jsonschema:"the notes that could not be written, empty when there are none"`
}

func registerTagRename(registry *tools.Registry, editor *edittags.UseCase) error {
	return tools.Add(registry, tools.Spec{
		Name:  "tag_rename",
		Title: "Rename tag",
		Description: "Rename a tag in the whole vault: in every note that has it, in the frontmatter key tags, with the tags nested " +
			"under it, so with Projects renamed to Work, Projects/Web becomes Work/Web. The tag is found in any case and the new " +
			"name is written as given; it may differ from the old one only in case, and river renamed to River changes every " +
			"spelling of the tag to River. The notes need not be listed or read first, and a note without the tag is not " +
			"written. When the vault has the new name as another tag, the two become one and isMerged is true; renaming back " +
			"does not split them. A tag no note has is an error. A note in failures could not be written and the others were; " +
			"call again with the same names for it, but when the new name is nested under the old one use tag_add and " +
			"tag_remove on that note, because a second rename moves the renamed tags again.",
		Effect:       tools.ReadWrite,
		Instructions: nil,
		Requires:     nil,
	}, func(ctx context.Context, in TagRenameInput) (TagRenameOutput, error) {
		vault := domain.VaultID(tools.GetVault(ctx))
		if vault == "" {
			return TagRenameOutput{}, errNoVault
		}
		result, err := editor.Rename(ctx, vault, in.From, in.To)
		if err != nil {
			return TagRenameOutput{}, err
		}
		failures := make([]TagRenameFailure, len(result.Failures))
		for i, one := range result.Failures {
			failures[i] = TagRenameFailure{Path: one.Path, Error: one.Err.Error()}
		}
		return TagRenameOutput{ChangedCount: result.ChangedCount, IsMerged: result.IsMerged, Failures: failures}, nil
	})
}
