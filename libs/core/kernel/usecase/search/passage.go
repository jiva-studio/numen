package search

import (
	"strconv"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// passageSource identifies one source for the per-source result limit. A file
// has a path. A plugin source has an opaque identity within a vault and collection.
type passageSource struct {
	path       string
	vault      domain.VaultID
	owner      string
	collection string
	id         string
}

// resultPlace names one passage. Several leaf chunks can match the same place.
type resultPlace struct {
	source   passageSource
	revision string
	selector domain.Selector
	start    int
	length   int
}

// passagePlaces holds the addresses supplied by the index for plugin chunks.
// Chunk IDs belong to one index and are unique across its participants.
type passagePlaces map[domain.ChunkID]resultPlace

func getCollectionPlaces(vault domain.VaultID, rankings []ParticipantResults) passagePlaces {
	var places passagePlaces
	for _, ranking := range rankings {
		for _, hit := range ranking.Results {
			target := hit.Collection
			if target == nil {
				continue
			}
			if places == nil {
				places = make(passagePlaces)
			}
			places[hit.ChunkID] = resultPlace{
				source:   passageSource{vault: vault, owner: target.PluginID, collection: target.Collection, id: target.SourceID},
				revision: strconv.FormatUint(target.Revision, 10), selector: domain.Selector(target.Selector),
				start: hit.Start, length: hit.Length,
			}
		}
	}
	return places
}

func (places passagePlaces) getPlace(hit domain.SearchResult) resultPlace {
	if place, ok := places[hit.ChunkID]; ok {
		return place
	}
	return resultPlace{
		source: passageSource{path: hit.Path},
		start:  hit.Start,
		length: hit.Length,
	}
}

func (places passagePlaces) selectPassages(rankings []ParticipantResults, each, limit int) []domain.SearchResult {
	fused := merge(rankings...)
	kept := places.collapse(fused, rankings, each, limit)
	return places.mergeScores(kept, rankings)
}
