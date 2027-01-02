package search

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestPluginPlacesIgnoreFileAndInvalidPluginPaths(t *testing.T) {
	places := getPassagePlaces("v", []ParticipantResults{{Results: []domain.SearchResult{
		{ChunkID: "ordinary", Kind: domain.KindNote, Path: "/plugin/example/chats/group/item"},
		{ChunkID: "invalid", Kind: domain.KindPlugin, Path: "not-a-plugin"},
		{ChunkID: "valid", Kind: domain.KindPlugin, Path: "/plugin/example/chats/group/item"},
	}}})
	if len(places) != 1 || places["valid"].source.owner != "example" {
		t.Errorf("places = %+v, want only the valid plugin path", places)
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
		got := chunksIn(places.selectPassages([]ParticipantResults{words}, Parameters{Each: tc.each, EachGroup: tc.each, Limit: 10}))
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
	got := places.selectPassages([]ParticipantResults{words, meaning}, Parameters{EachGroup: 2, Limit: 3})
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

func TestPluginGroupLimitKeepsDifferentSourcesAndCollapsesChunks(t *testing.T) {
	const group = "/plugin/example/history/one/"
	ranking := []ParticipantResults{{Results: []domain.SearchResult{
		{Path: group + "a", Kind: domain.KindPlugin, ChunkID: "1", Start: 0, Length: 10},
		{Path: group + "a", Kind: domain.KindPlugin, ChunkID: "2", Start: 10, Length: 10},
		{Path: group + "b", Kind: domain.KindPlugin, ChunkID: "3", Start: 0, Length: 10},
		{Path: group + "c", Kind: domain.KindPlugin, ChunkID: "4", Start: 0, Length: 10},
		{Path: "/plugin/example/history/two/d", Kind: domain.KindPlugin, ChunkID: "5", Start: 0, Length: 10},
	}}}
	places := getPassagePlaces("vault", ranking)
	hits := places.selectPassages(ranking, Parameters{EachGroup: 2, Limit: 3})
	if len(hits) != 3 || hits[0].ChunkID != "1" || hits[1].ChunkID != "3" || hits[2].ChunkID != "5" {
		t.Fatalf("group limit: %v", hits)
	}
}
