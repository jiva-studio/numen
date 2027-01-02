package searchquery

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// Deps is what the searches read. MaxResults is the most results one search holds.
type Deps struct {
	Cancels     Cancels
	Tasks       Tasks
	Clock       Clock
	Entropy     machineport.Entropy
	Policy      searchrun.Policy
	Generations IndexGenerations
	Run         RunQuery
	Check       QueryCheck
	Names       PluginNames
	GetCatalog  func() searchquery.Catalog
	Rows        RerankRows
	MaxResults  int
}

// SearchRuns is the use cases of the searches plugins start, sharing one store and one count of running
// searches.
type SearchRuns struct {
	Start     *StartSearch
	Get       *GetSearch
	Remove    *DeleteSearch
	Functions *ListSearchFunctions
	Check     QueryCheck
	Reranking *GetRerankingRevision
}

// NewSearchRuns creates the use cases of the searches over deps.
func NewSearchRuns(deps Deps) SearchRuns {
	kept := NewSearches(deps.Cancels, deps.Tasks, deps.Clock, deps.Entropy, deps.Policy)
	return SearchRuns{
		Start: &StartSearch{
			kept: kept, generations: deps.Generations, run: deps.Run, names: deps.Names, maxResults: deps.MaxResults,
		},
		Get:       &GetSearch{kept: kept, generations: deps.Generations},
		Remove:    &DeleteSearch{kept: kept},
		Functions: &ListSearchFunctions{getCatalog: deps.GetCatalog},
		Check:     deps.Check,
		Reranking: &GetRerankingRevision{rows: deps.Rows},
	}
}
