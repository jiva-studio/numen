package search

import "github.com/jiva-studio/numen/libs/shared/note/domain"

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

// selectPassages fuses the participants, limits the passages per source and
// combines the scores of all hits at each retained place.
func (places passagePlaces) selectPassages(rankings []ParticipantResults, each, limit int) []domain.SearchResult {
	fused := merge(rankings...)
	kept := places.collapse(fused, rankings, each, limit)
	return places.mergeScores(kept, rankings)
}
