package search

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type recordedCollectionRanker struct {
	rankings []ParticipantResults
}

func (r recordedCollectionRanker) RankCollection(context.Context, domain.Vault, string, Parameters) ([]ParticipantResults, error) {
	return r.rankings, nil
}

func TestChatSearchKeepsPassagesFromDifferentConversations(t *testing.T) {
	first := domain.SearchResult{ChunkID: "collection:1", Kind: domain.KindChat, Text: "wolves", Length: 6,
		Collection: &domain.CollectionTarget{SourceID: "one", Selector: "message", Revision: 1}}
	second := first
	second.ChunkID = "collection:2"
	second.Collection = &domain.CollectionTarget{SourceID: "two", Selector: "message", Revision: 1}
	ranker := recordedCollectionRanker{rankings: []ParticipantResults{{Results: []domain.SearchResult{first, second}}}}
	finder := Search{Collections: ranker}
	results, err := finder.Execute(t.Context(), domain.Vault{ID: "vault"}, "wolves", Parameters{
		Kinds: []domain.SourceKind{domain.KindChat}, Limit: 2, Each: 1,
	})
	if err != nil || len(results) != 2 || results[0].Collection.SourceID != "one" || results[1].Collection.SourceID != "two" {
		t.Fatalf("collection search: %+v, %v", results, err)
	}
}

func TestEqualPassagesRemainDistinctAcrossSources(t *testing.T) {
	first := passageSource{vault: "v", owner: "org.example", collection: "current", id: "one"}
	second := first
	second.id = "two"
	places := passagePlaces{
		"1": {source: first, selector: "a", length: 12},
		"2": {source: second, selector: "a", length: 12},
		"3": {source: first, selector: "b", length: 12},
	}
	words := ParticipantResults{Results: []domain.SearchResult{
		{ChunkID: "1", Text: "same passage", Length: 12},
		{ChunkID: "2", Text: "same passage", Length: 12},
		{ChunkID: "3", Text: "same passage", Length: 12},
		{ChunkID: "4", Path: "one", Text: "same passage", Length: 12},
	}}
	for _, tc := range []struct {
		each int
		want []domain.ChunkID
	}{
		{each: 1, want: []domain.ChunkID{"1", "2", "4"}},
		{each: 2, want: []domain.ChunkID{"1", "2", "3", "4"}},
	} {
		got := chunksIn(places.selectPassages([]ParticipantResults{words}, tc.each, 10))
		if !slices.Equal(got, tc.want) {
			t.Errorf("limit %d per source returned %v, want %v", tc.each, got, tc.want)
		}
	}
}

func TestScoresFollowOnlyTheSamePassage(t *testing.T) {
	source := passageSource{vault: "v", owner: "org.example", collection: "current", id: "one"}
	places := passagePlaces{
		"1": {source: source, revision: "1", selector: "a", length: 8},
		"2": {source: source, revision: "1", selector: "a", length: 8},
		"3": {source: source, revision: "1", selector: "b", length: 8},
	}
	words := ParticipantResults{Results: []domain.SearchResult{
		{ChunkID: "1", WordScore: new(0.3)},
		{ChunkID: "3", WordScore: new(0.7)},
	}}
	meaning := ParticipantResults{Results: []domain.SearchResult{
		{ChunkID: "2", Similarity: new(0.8)},
	}}
	got := places.selectPassages([]ParticipantResults{words, meaning}, 2, 3)
	if len(got) != 2 || got[0].ChunkID != "1" || got[1].ChunkID != "3" {
		t.Fatalf("got %v, want the first hit of each passage", chunksIn(got))
	}
	if got[0].Similarity == nil || *got[0].Similarity != 0.8 || got[0].WordScore == nil || *got[0].WordScore != 0.3 {
		t.Errorf("the two hits of the first passage gave %+v", got[0])
	}
	if got[1].Similarity != nil || got[1].WordScore == nil || *got[1].WordScore != 0.7 {
		t.Errorf("scores from another passage changed the second hit: %+v", got[1])
	}
}
