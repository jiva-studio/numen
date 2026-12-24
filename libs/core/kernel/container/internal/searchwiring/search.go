// Package searchwiring wires the search of the notes and the search runs of a window.
package searchwiring

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostsearch"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedqueries"
	searchusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
)

func NewSearch(c vaultwiring.TextSearch, db *vaultwiring.Index, asking searchsourceport.Source, status searchusecase.SourceStatus) searchusecase.Search {
	var participants []searchusecase.Participant
	if asking != nil {
		participants = []searchusecase.Participant{searchusecase.NewSource(asking, db.Chunks().Search())}
	}
	finder := NewSearchOver(c, db.Chunks().Search(), participants, status)
	finder.Collections = c.Collections
	return finder
}

func NewSearchOver(c vaultwiring.TextSearch, queries searchusecase.LexicalQueries, sources []searchusecase.Participant, status searchusecase.SourceStatus) searchusecase.Search {
	searching := searchusecase.New(queries, c.VaultReaders, c.TextReaders, sources, status)
	if workers := c.Workers; workers > 0 {
		searching.Extractors = workers
	}
	return searching
}

func NewFloorPolicy(db *vaultwiring.Index, hint searchusecase.FloorHint, errorHandler func(error)) searchusecase.FloorPolicy {
	return searchusecase.NewFloorPolicy(db.Vaults().SearchFloors(), hint, errorHandler)
}

// GetSourceStatus reports on the task list of a window a search source that fails as a search by words only, until
// a source answers again.
func GetSourceStatus(tasks editor.SearchTasks) searchusecase.SourceStatus {
	return searchusecase.SourceStatus{ReportFailure: tasks.ReportWordsAlone, ReportAnswered: tasks.ClearWordsAlone}
}

func BuildPluginSearch(c vaultwiring.TextSearch, db *vaultwiring.Index, source vaultwiring.SourceAccess, tasks editor.SearchTasks, stats *searchusecase.Stats) hostsearch.Search {
	return hostsearch.Search{
		Collections:  hostsearch.NewCollections(db.Chunks().Collections()),
		PluginSearch: getSearchModel(db, source, tasks, stats),
		TextSearch:   searchusecase.NewSearchText(NewSearch(c, db, source.SearchSource, GetSourceStatus(tasks))),
	}
}

func getSearchModel(db *vaultwiring.Index, source vaultwiring.SourceAccess, tasks editor.SearchTasks, stats *searchusecase.Stats) searchusecase.PluginSearch {
	return searchusecase.NewPluginSearch(searchusecase.PluginSearchDeps{
		Samples: db.Vaults().SearchFloors(), Nearest: searchusecase.NewGetBestSimilarity(db.Chunks().Search()),
		Places: searchusecase.NewFindNearest(db.Chunks().Search()), Progress: db.Chunks().Vectors(),
		Stats: stats, Policy: NewFloorPolicy(db, source.FloorHint, tasks.ReportFloorError),
		Source: source.SearchSource, EmbedQueries: newEmbedQueries(source.Queries),
	})
}

func NewCollectionRanker(reader hostsearch.CollectionReader, db *vaultwiring.Index, source vaultwiring.SourceAccess, tasks editor.SearchTasks, stats *searchusecase.Stats) searchusecase.CollectionRanker {
	return hostsearch.CollectionRanker{Reader: reader, Store: db.Chunks().Collections(), Model: getSearchModel(db, source, tasks, stats)}
}

func newEmbedQueries(queries searchsourceport.QueryEmbedder) searchusecase.EmbedTexts {
	if queries == nil {
		return nil
	}
	return embedqueries.New(queries).EmbedTexts
}
