// Package searchwiring wires the search of the notes and the search runs of a window.
package searchwiring

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostsearch"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedqueries"
	searchusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
)

func NewSearch(c vaultwiring.TextSearch, db *vaultwiring.Index, asking searchsourceport.Source, errorHandler func(error), reportAnswered func()) searchusecase.Search {
	var participants []searchusecase.Participant
	if asking != nil {
		participants = []searchusecase.Participant{searchusecase.NewSource(asking, db.ChunkSearch())}
	}
	return NewSearchOver(c, db.ChunkSearch(), participants, errorHandler, reportAnswered)
}

func NewSearchOver(c vaultwiring.TextSearch, queries searchusecase.LexicalQueries, sources []searchusecase.Participant, errorHandler func(error), reportAnswered func()) searchusecase.Search {
	searching := searchusecase.New(queries, c.VaultReaders, c.TextReaders, sources, errorHandler, reportAnswered)
	if workers := c.Workers; workers > 0 {
		searching.Extractors = workers
	}
	return searching
}

func NewFloorPolicy(db *vaultwiring.Index, hint searchusecase.FloorHint, errorHandler func(error)) searchusecase.FloorPolicy {
	return searchusecase.NewFloorPolicy(db.SearchFloors(), hint, errorHandler)
}

func BuildPluginSearch(c vaultwiring.TextSearch, db *vaultwiring.Index, source vaultwiring.SourceAccess, errorHandler func(error), stats *searchusecase.Stats) hostsearch.Search {
	policy := NewFloorPolicy(db, source.FloorHint, errorHandler)
	return hostsearch.Search{
		PluginSearch: searchusecase.NewPluginSearch(searchusecase.PluginSearchDeps{
			Samples: db.SearchFloors(), Nearest: searchusecase.NewGetBestSimilarity(db.ChunkSearch()),
			Places: searchusecase.NewFindNearest(db.ChunkSearch()), Progress: db.ChunkVectors(),
			Stats: stats, Policy: policy, Source: source.SearchSource, EmbedQueries: newEmbedQueries(source.Queries),
		}),
		TextSearch: searchusecase.NewSearchText(NewSearch(c, db, source.SearchSource, errorHandler, nil)),
	}
}

func newEmbedQueries(queries searchsourceport.QueryEmbedder) searchusecase.EmbedTexts {
	if queries == nil {
		return nil
	}
	return embedqueries.New(queries).EmbedTexts
}
