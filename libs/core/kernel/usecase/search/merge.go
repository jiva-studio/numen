package search

import (
	"cmp"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// rankConstant flattens the head of a ranking: first place is worth 1/61 and
// second 1/62, so a chunk two participants placed well outscores one that either
// placed first alone.
//
// 60 is the constant reciprocal rank fusion uses.
const rankConstant = 60

func merge(rankings ...ParticipantResults) []domain.SearchResult {
	score := map[domain.ChunkID]float64{}
	observed := map[domain.ChunkID]domain.SearchResult{}
	for _, ranking := range rankings {
		for i, p := range ranking.Results {
			score[p.ChunkID] += 1 / float64(rankConstant+i+1)
			if _, target := observed[p.ChunkID]; !target {
				observed[p.ChunkID] = p
			}
		}
	}

	fused := make([]domain.SearchResult, 0, len(observed))
	for _, p := range observed {
		fused = append(fused, p)
	}
	slices.SortFunc(fused, func(a, b domain.SearchResult) int {
		if delta := cmp.Compare(score[b.ChunkID], score[a.ChunkID]); delta != 0 {
			return delta
		}
		if step := cmp.Compare(a.Path, b.Path); step != 0 {
			return step
		}
		return cmp.Compare(a.ChunkID, b.ChunkID)
	})
	return fused
}

func (places passagePlaces) getLeadingSections(rankings []ParticipantResults) map[passageSource]domain.SearchResult {
	sections := map[passageSource]domain.SearchResult{}
	for _, ranking := range rankings {
		if !ranking.IsLeading {
			continue
		}
		for _, p := range ranking.Results {
			source := places.getPlace(p).source
			if _, target := sections[source]; !target {
				sections[source] = p
			}
		}
	}
	return sections
}

func (places passagePlaces) collapse(fused []domain.SearchResult, rankings []ParticipantResults, p Parameters) []domain.SearchResult {
	sections := places.getLeadingSections(rankings)
	out := make([]domain.SearchResult, 0, min(p.Limit, len(fused)))
	sourceCounts := map[passageSource]int{}
	seenSources := map[passageSource]bool{}
	targetVal := map[resultPlace]bool{}

	keep := func(hit domain.SearchResult) bool {
		pos := places.getPlace(hit)
		if targetVal[pos] || sourceCounts[pos.source] >= pos.source.getLimit(p) {
			return true
		}
		targetVal[pos] = true
		sourceCounts[pos.source]++
		out = append(out, hit)
		return len(out) < p.Limit
	}

	for _, hit := range fused {
		source := places.getPlace(hit).source
		if section, has := sections[source]; has && !seenSources[source] {
			seenSources[source] = true
			if !keep(section) {
				break
			}
		}
		if !keep(hit) {
			break
		}
	}
	return out
}

// placeScores is the best similarity and the best word score of the hits at one place.
type placeScores struct {
	similarity *float64
	wordScore  *float64
}

func (places passagePlaces) mergeScores(kept []domain.SearchResult, rankings []ParticipantResults) []domain.SearchResult {
	best := map[resultPlace]placeScores{}
	for _, ranking := range rankings {
		for _, p := range ranking.Results {
			pos := places.getPlace(p)
			scores := best[pos]
			scores.similarity = getHigher(scores.similarity, p.Similarity)
			scores.wordScore = getHigher(scores.wordScore, p.WordScore)
			best[pos] = scores
		}
	}
	for i, p := range kept {
		scores := best[places.getPlace(p)]
		kept[i].Similarity, kept[i].WordScore = scores.similarity, scores.wordScore
	}
	return kept
}

func getHigher(current, candidate *float64) *float64 {
	if candidate == nil || (current != nil && *current >= *candidate) {
		return current
	}
	value := *candidate
	return &value
}
