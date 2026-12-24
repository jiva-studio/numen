// Package hostsearch lends the search index and the search floor of the vaults to the plugins that
// call the host.
package hostsearch

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	searchqueryusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
)

// Search lends the search index and the search floors of the vaults to the plugins. It implements the
// capabilities of hostendpoint.SearchAccess.
type Search struct {
	search.PluginSearch
	TextSearch  *search.SearchText
	Collections hostendpoint.CollectionWriter
}

// SearchText returns search results matching the query, by keywords and, when a search source exists, by
// the source.
func (s Search) SearchText(ctx context.Context, v domain.Vault, q plugin.SearchResultQuery) ([]domain.SearchResult, error) {
	return s.TextSearch.Execute(ctx, v, search.SearchResultQuery{
		ChatScope: q.ChatScope,
		Query:     q.Query, Limit: q.Limit, ResultsPerSource: q.ResultsPerSource, Kinds: q.Kinds, PathPrefix: q.PathPrefix,
	})
}

// CreateAccess returns the capabilities of the search the way hostendpoint serves them, with the searches of the
// query language.
func (s Search) CreateAccess(runs *searchqueryusecase.SearchRuns, wake func(domain.VaultID)) *hostendpoint.SearchAccess {
	return &hostendpoint.SearchAccess{SearchIndex: s, TextSearch: s, SearchFloors: s, Runs: runs, Collections: s.Collections, WakeCollections: wake}
}
