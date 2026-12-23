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
		Name:         "tag_rename",
		Title:        "Rename tag",
		Description:  "Rename a tag in every note of the vault that has it, with the tags nested under it.",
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
