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

func NewSearchRuns(
	tasks *run.Tasks, generations *indexgeneration.Generations, find *queryusecase.FindSearchResults,
	getPluginName func(pluginID string) string, manifests pluginmanifest.Manifests, clock vaultwiring.Clock,
	rows queryusecase.RerankRows,
) *queryusecase.SearchRuns {
	runs := queryusecase.NewSearchRuns(queryusecase.Deps{
		Cancels:     searchcancel.NewSearches(clock),
		Tasks:       tasks,
		Clock:       clock,
		Entropy:     vaultwiring.GetEntropy(),
		Policy:      searchrundomain.DefaultPolicy(),
		Generations: generations,
		Run:         find.Execute,
		Check:       queryusecase.NewCheckSearchQuery(find),
		Names:       getPluginName,
		GetCatalog:  GetSearchCatalog(manifests),
		MaxResults:  find.Limits.MaxLimit,
		Rows:        rows,
	})
	return &runs
}

func GetSearchCatalog(manifests pluginmanifest.Manifests) func() searchquerydomain.Catalog {
	return manifests.GetSearchCatalog
}
