package search

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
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

func (s passageSource) getLimit(p Parameters) int {
	if s.owner != "" {
		return p.EachGroup
	}
	return p.Each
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

func (places passagePlaces) selectPassages(rankings []ParticipantResults, p Parameters) []domain.SearchResult {
	fused := merge(rankings...)
	kept := places.collapse(fused, rankings, p)
	return places.mergeScores(kept, rankings)
}

func getPassagePlaces(vault domain.VaultID, rankings []ParticipantResults) passagePlaces {
	places := passagePlaces{}
	for _, ranking := range rankings {
		for _, hit := range ranking.Results {
			if hit.Kind != domain.KindPlugin {
				continue
			}
			key, ok := source.ParsePluginPath(hit.Path)
			if !ok {
				continue
			}
			places[hit.ChunkID] = resultPlace{
				source:   passageSource{vault: vault, owner: key.Owner, collection: key.Collection, id: key.GroupID},
				revision: hit.FileHash, selector: domain.Selector(key.SourceID),
			}
		}
	}
	return places
}
