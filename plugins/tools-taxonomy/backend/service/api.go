package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/listtags"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/settags"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/tagcache"
)

func mountAPI(s *server.Server, cache *tagcache.Caches, setter *settags.UseCase, lister *listtags.UseCase) {
	a := s.NewAPI(api.Service)
	server.Handle(a, api.MethodGetTags, func(ctx context.Context, _ api.GetTagsRequest) (api.TagList, error) {
		return getTags(ctx, lister)
	})
	server.Handle(a, api.MethodSetTags, func(ctx context.Context, request api.SetTagsRequest) (api.SetTagsResult, error) {
		return setTags(ctx, setter, request)
	})
	server.Handle(a, api.MethodGetTagMap, func(ctx context.Context, _ api.GetTagMapRequest) (api.TagMap, error) {
		return getTagMap(ctx, cache)
	})
}

func getRequestVault(ctx context.Context) (domain.VaultID, error) {
	id := host.GetRequestVault(server.GetHeader(ctx))
	if id == "" {
		return "", server.NewAPIError(server.CodeFailedPrecondition, "error.noVault")
	}
	return id, nil
}

func convertError(ctx context.Context, err error) error {
	logFailure(ctx, err)
	switch {
	case errors.Is(err, host.ErrNoVault):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.noVault")
	case errors.Is(err, host.ErrReadOnly):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.readOnly")
	case errors.Is(err, host.ErrPermissionDenied):
		return server.NewAPIError(server.CodePermissionDenied, "error.internal")
	}
	return server.NewAPIError(server.CodeInternal, "error.internal")
}

func getNoteErrorKey(err error) string {
	switch {
	case errors.Is(err, host.ErrStale):
		return "error.noteChanged"
	case errors.Is(err, host.ErrNotExist):
		return "error.noNote"
	case errors.Is(err, host.ErrLockedByAnother):
		return "error.fileLocked"
	case errors.Is(err, host.ErrReadOnly):
		return "error.readOnly"
	}
	return "error.internal"
}

func logFailure(ctx context.Context, err error) {
	if ctx.Err() == nil {
		slog.WarnContext(ctx, "a method of the tags failed", "error", err)
	}
}

func getTagMap(ctx context.Context, cache *tagcache.Caches) (api.TagMap, error) {
	id, err := getRequestVault(ctx)
	if err != nil {
		return api.TagMap{}, err
	}
	found, err := cache.GetMap(ctx, id)
	if err != nil {
		return api.TagMap{}, convertError(ctx, fmt.Errorf("get the tag map: %w", err))
	}
	return api.TagMap{Tags: found}, nil
}

func getTags(ctx context.Context, lister *listtags.UseCase) (api.TagList, error) {
	id, err := getRequestVault(ctx)
	if err != nil {
		return api.TagList{}, err
	}
	listing, err := lister.Execute(ctx, id)
	if err != nil {
		return api.TagList{}, convertError(ctx, err)
	}
	list := api.TagList{Tags: make([]api.TagCount, len(listing.Tags)), Recent: listing.Recent}
	for i, one := range listing.Tags {
		list.Tags[i] = api.TagCount{Tag: one.Tag, Count: one.Count}
	}
	return list, nil
}

func setTags(ctx context.Context, setter *settags.UseCase, request api.SetTagsRequest) (api.SetTagsResult, error) {
	id, err := getRequestVault(ctx)
	if err != nil {
		return api.SetTagsResult{}, err
	}
	results, err := setter.Execute(ctx, id, request.Paths, request.Toggles)
	if err != nil {
		return api.SetTagsResult{}, convertError(ctx, fmt.Errorf("set the tags: %w", err))
	}
	notes := make([]api.NoteTags, len(results))
	for i, one := range results {
		notes[i] = api.NoteTags{Path: one.Path, Tags: append([]string{}, one.Tags...), Error: ""}
		if one.Err != nil {
			logFailure(ctx, fmt.Errorf("set the tags of %s: %w", one.Path, one.Err))
			notes[i].Error = getNoteErrorKey(one.Err)
		}
	}
	return api.SetTagsResult{Notes: notes}, nil
}
