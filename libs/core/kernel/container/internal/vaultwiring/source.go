package vaultwiring

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
)

// SourceAccess supplies the active plugin's capabilities to search and indexing.
type SourceAccess struct {
	SearchSource searchsourceport.Source
	Watcher      indexing.DescriptionWatcher
	Queries      searchquery.QuerySource
	FloorHint    search.FloorHint
}

func GetSourceAccess(source *sourcebridge.Source) SourceAccess {
	if source == nil {
		return SourceAccess{}
	}
	return SourceAccess{SearchSource: source, Watcher: source, Queries: source, FloorHint: source.GetFloorHint}
}

// SourceOpener opens the search source of the installation and follows it with the chunk size and the health of its plugin; isWatching also reports the failed reads of its description.
type SourceOpener func(ctx context.Context, isWatching bool) (*sourcebridge.Source, func() error, error)
