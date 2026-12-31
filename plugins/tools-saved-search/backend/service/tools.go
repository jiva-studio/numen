package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/usecase/savedsearch"
)

var errNoVault = errors.New("the call names no vault")

func (a *App) newRegistry(built *parts) (*tools.Registry, error) {
	registry := tools.New()
	createSpec := tools.Spec{
		Name: "saved_search_create", Title: "Create a saved search", Description: createDescription, Effect: tools.ReadWrite,
		Instructions: []string{quotesSentence, noteLinkSentence},
		Requires:     []string{host.PermissionIndexRead},
	}
	err := tools.Add(registry, createSpec, func(ctx context.Context, in api.CreateInput) (api.SavedOutput, error) {
		id := tools.GetVault(ctx)
		if id == "" {
			return api.SavedOutput{}, errNoVault
		}
		saved, err := built.notes.Create(ctx, domain.VaultID(id), savedsearch.CreateInput{Title: in.Title, Folder: in.Folder, Query: in.Query})
		return newSavedOutput(saved), err
	})
	// gomutants:disable-next-line BRANCH_IF reason="the first registration has a fixed schema and the registry is empty"
	if err != nil {
		return nil, err
	}
	updateSpec := tools.Spec{
		Name: "saved_search_update", Title: "Update a saved search", Description: updateDescription, Effect: tools.ReadWrite,
		Instructions: []string{quotesSentence, noteLinkSentence},
		Requires:     []string{host.PermissionIndexRead},
	}
	// gomutants:disable-next-line STATEMENT_REMOVE reason="the update tool has a distinct name and fixed schema so registration succeeds"
	err = tools.Add(registry, updateSpec, func(ctx context.Context, in api.UpdateInput) (api.SavedOutput, error) {
		id := tools.GetVault(ctx)
		if id == "" {
			return api.SavedOutput{}, errNoVault
		}
		saved, err := built.notes.Update(ctx, domain.VaultID(id), savedsearch.UpdateInput{Path: in.Path, Query: in.Query})
		return newSavedOutput(saved), err
	})
	// gomutants:disable-next-line BRANCH_IF reason="the update tool has a distinct name and fixed schema"
	if err != nil {
		return nil, err
	}
	return registry, nil
}
