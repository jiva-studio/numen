package searchwiring

import (
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	searchquerydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	searchrundomain "github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexgeneration"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginmanifest"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
	queryusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
)

// SearchRunParts is what the searches plugins start are wired from.
type SearchRunParts struct {
	Tasks         *run.Tasks
	Generations   *indexgeneration.Generations
	Find          *queryusecase.FindSearchResults
	GetPluginName func(pluginID string) string
	Manifests     pluginmanifest.Manifests
	Clock         vaultwiring.Clock
	Rows          queryusecase.RerankRows
}

// NewSearchRuns wires the use cases of the searches plugins start.
func NewSearchRuns(parts SearchRunParts) *queryusecase.SearchRuns {
	runs := queryusecase.NewSearchRuns(queryusecase.Deps{
		Cancels:     searchcancel.NewSearches(parts.Clock),
		Tasks:       parts.Tasks,
		Clock:       parts.Clock,
		Entropy:     vaultwiring.GetEntropy(),
		Policy:      searchrundomain.DefaultPolicy(),
		Generations: parts.Generations,
		Run:         parts.Find.Execute,
		Check:       queryusecase.NewCheckSearchQuery(parts.Find),
		Names:       parts.GetPluginName,
		GetCatalog:  GetSearchCatalog(parts.Manifests),
		MaxResults:  parts.Find.Limits.MaxLimit,
		Rows:        parts.Rows,
	})
	return &runs
}

func GetSearchCatalog(manifests pluginmanifest.Manifests) func() searchquerydomain.Catalog {
	return manifests.GetSearchCatalog
}
