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
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchslot"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchstore"
)

func NewSearchRuns(
	tasks *run.Tasks, generations *indexgeneration.Generations, find *queryusecase.FindSearchResults,
	getPluginName func(pluginID string) string, manifests pluginmanifest.Manifests, clock vaultwiring.Clock,
) *queryusecase.SearchRuns {
	runs := queryusecase.NewSearchRuns(queryusecase.Deps{
		Store:       searchstore.New(),
		Cancels:     searchcancel.NewSearches(clock),
		Tasks:       tasks,
		Clock:       clock,
		CreateTimer: clock.StartTimer,
		Policy:      searchrundomain.DefaultPolicy(),
		Slots:       searchslot.New(searchrundomain.DefaultPolicy().MaxRunning),
		Generations: generations,
		Run:         find.Execute,
		Names:       getPluginName,
		GetCatalog:  GetSearchCatalog(manifests),
		MaxResults:  find.Limits.MaxLimit,
	})
	return &runs
}

func GetSearchCatalog(manifests pluginmanifest.Manifests) func() searchquerydomain.Catalog {
	return func() searchquerydomain.Catalog {
		return searchquerydomain.MergeCatalog(
			searchquerydomain.CreateCatalog(searchquerydomain.ListKinds(manifests.ListReaderTypes())), manifests.ListSearchFunctions(),
		)
	}
}
