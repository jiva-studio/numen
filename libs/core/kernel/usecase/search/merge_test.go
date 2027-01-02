package search

import (
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func newRanking(chunks ...domain.ChunkID) []domain.SearchResult {
	out := make([]domain.SearchResult, 0, len(chunks))
	for _, c := range chunks {
		out = append(out, domain.SearchResult{ChunkID: c, Path: "s"})
	}
	return out
}

func chunksIn(results []domain.SearchResult) []domain.ChunkID {
	out := make([]domain.ChunkID, 0, len(results))
	for _, p := range results {
		out = append(out, p.ChunkID)
	}
	return out
}

func collapse(fused []domain.SearchResult, rankings []ParticipantResults, each, limit int) []domain.SearchResult {
	return passagePlaces(nil).collapse(fused, rankings, Parameters{Each: each, Limit: limit})
}

func TestMergeOrdersEqualRanksByPathThenChunkAndPreservesFirstResult(t *testing.T) {
	got := merge(
		ParticipantResults{Results: []domain.SearchResult{{ChunkID: "shared", Path: "z.md", Title: "First"}, {ChunkID: "a", Path: "b.md"}}},
		ParticipantResults{Results: []domain.SearchResult{{ChunkID: "shared", Path: "z.md", Title: "Second"}, {ChunkID: "c", Path: "a.md"}}},
		ParticipantResults{Results: []domain.SearchResult{{ChunkID: "shared", Path: "z.md"}, {ChunkID: "b", Path: "a.md"}}},
	)
	want := []domain.ChunkID{"shared", "b", "c", "a"}
	if !slices.Equal(chunksIn(got), want) || got[0].Title != "First" {
		t.Fatalf("merged results: %+v, want %v with first title", got, want)
	}
}

func TestReciprocalRanksNearTheOrderThreshold(t *testing.T) {
	for _, tc := range []struct {
		second, last int
		want         string
	}{
		{14, 34, "a"}, {23, 70, "b"},
	} {
		first := make([]domain.SearchResult, tc.second)
		next := make([]domain.SearchResult, tc.last)
		for i := range first {
			first[i].ChunkID = domain.ChunkID(fmt.Sprintf("x%d", i))
		}
		for i := range next {
			next[i].ChunkID = domain.ChunkID(fmt.Sprintf("y%d", i))
		}
		first[0].ChunkID = "a"
		next[tc.last-1].ChunkID = "a"
		first[tc.second-1].ChunkID = "b"
		next[tc.second-1].ChunkID = "b"
		results := merge(ParticipantResults{Results: first}, ParticipantResults{Results: next})
		var pair []domain.ChunkID
		for _, hit := range results {
			if hit.ChunkID == "a" || hit.ChunkID == "b" {
				pair = append(pair, hit.ChunkID)
			}
		}
		if len(pair) != 2 || string(pair[0]) != tc.want {
			t.Errorf("ranks 1/%d vs %d/%d: order = %v, want %s first", tc.last, tc.second, tc.second, pair, tc.want)
		}
	}
}

func TestLeadingSectionsRespectTheTotalLimit(t *testing.T) {
	lead := domain.SearchResult{ChunkID: "lead", Path: "a.md", Start: 1}
	hit := domain.SearchResult{ChunkID: "hit", Path: "a.md", Start: 10}
	rankings := []ParticipantResults{{Results: []domain.SearchResult{hit}}, {IsLeading: true, Results: []domain.SearchResult{lead}}}
	got := collapse([]domain.SearchResult{hit}, rankings, 2, 1)
	if !slices.Equal(chunksIn(got), []domain.ChunkID{"lead"}) {
		t.Errorf("chunks = %v, want the leading section only", chunksIn(got))
	}
}

func TestTheFusedOrderIsTheSumOfReciprocalRanks(t *testing.T) {
	// The formula is pinned here, because everything above it is unchanged by a
	// merge that ranks differently and nothing else notices.
	for _, c := range []struct {
		name  string
		words []domain.ChunkID
		dense []domain.ChunkID
		want  []domain.ChunkID
	}{
		{
			name:  "one ranking is passed through",
			words: []domain.ChunkID{"1", "2", "3"},
			want:  []domain.ChunkID{"1", "2", "3"},
		},
		{
			// 2 scores 1/62 + 1/61, above 1's single 1/61.
			name:  "agreed second beats a lone first",
			words: []domain.ChunkID{"1", "2"},
			dense: []domain.ChunkID{"2", "3"},
			want:  []domain.ChunkID{"2", "1", "3"},
		},
		{
			// Both halves put it first: 2/61 against 1/61 for each of the rest.
			name:  "agreed first stays first",
			words: []domain.ChunkID{"1", "2", "3"},
			dense: []domain.ChunkID{"1", "3", "2"},
			want:  []domain.ChunkID{"1", "2", "3"},
		},
		{
			// 1 is 1/61 + 1/64 = 0.03202, above 5 at 1/65 + 1/61 = 0.03178: the
			// half that placed each of them first is outweighed by where the
			// other half put it.
			name:  "both halves count, and where the second one placed it decides",
			words: []domain.ChunkID{"1", "2", "3", "4", "5"},
			dense: []domain.ChunkID{"5", "6", "7", "1"},
			want:  []domain.ChunkID{"1", "5", "2", "6", "3", "7", "4"},
		},
		{
			// Nothing agrees, so both halves' first places tie and the chunk
			// decides.
			name:  "a tie is broken by the chunk, so one index gives one answer",
			words: []domain.ChunkID{"9"},
			dense: []domain.ChunkID{"4"},
			want:  []domain.ChunkID{"4", "9"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			var rankings []ParticipantResults
			rankings = append(rankings, ParticipantResults{Results: newRanking(c.words...)})
			if c.dense != nil {
				rankings = append(rankings, ParticipantResults{Results: newRanking(c.dense...)})
			}
			got := chunksIn(merge(rankings...))
			if !slices.Equal(got, c.want) {
				t.Errorf("fused order %v, want %v", got, c.want)
			}
		})
	}
}

func TestOneDocumentConsumesOneResult(t *testing.T) {
	// One search result per source, so an answer names each document once.
	fused := []domain.SearchResult{
		{ChunkID: "1", Path: "book.epub"},
		{ChunkID: "2", Path: "book.epub"},
		{ChunkID: "3", Path: "note.md"},
		{ChunkID: "4", Path: "book.epub"},
	}
	got := collapse(fused, nil, 1, 10)
	if len(got) != 2 {
		t.Fatalf("%d results, want one per document: %+v", len(got), got)
	}
	if got[0].ChunkID != "1" || got[1].ChunkID != "3" {
		t.Errorf("the best-ranked chunk of each document is not what survived: %+v", got)
	}
}

func TestCollapse_DocumentUsesNamedSection(t *testing.T) {
	// The paragraph that mentions the words most often ranks first in the fused
	// order, and the section carrying the name is further down.
	fused := []domain.SearchResult{
		{ChunkID: "2", Path: "book.epub"},
		{ChunkID: "3", Path: "note.md"},
		{ChunkID: "1", Path: "book.epub"},
	}
	named := []domain.SearchResult{{ChunkID: "1", Path: "book.epub"}}

	got := collapse(fused, []ParticipantResults{{Results: named, IsLeading: true}}, 1, 10)
	if len(got) != 2 {
		t.Fatalf("%d results, want one per document: %+v", len(got), got)
	}
	if got[0].ChunkID != "1" {
		t.Errorf("the book answered with chunk %s, want the section it names", got[0].ChunkID)
	}
	if got[0].Path != "book.epub" || got[1].Path != "note.md" {
		t.Errorf("the documents came back in another order: %+v", got)
	}
}

func TestADocumentWithNoSectionOfThatNameIsUnchanged(t *testing.T) {
	fused := []domain.SearchResult{
		{ChunkID: "2", Path: "book.epub"},
		{ChunkID: "1", Path: "book.epub"},
	}
	named := []domain.SearchResult{{ChunkID: "9", Path: "other.epub"}}

	got := collapse(fused, []ParticipantResults{{Results: named, IsLeading: true}}, 1, 10)
	if len(got) != 1 || got[0].ChunkID != "2" {
		t.Errorf("got %+v, want the best-ranked chunk of the book", got)
	}
}

func TestCollapse_LimitsResultsPerDocument(t *testing.T) {
	fused := []domain.SearchResult{
		{ChunkID: "1", Path: "book.epub", Start: 0, Length: 10},
		{ChunkID: "2", Path: "book.epub", Start: 90, Length: 10},
		{ChunkID: "3", Path: "note.md", Start: 0, Length: 10},
		{ChunkID: "4", Path: "book.epub", Start: 500, Length: 10},
	}

	got := collapse(fused, nil, 2, 10)
	if len(got) != 3 {
		t.Fatalf("%d results, want two of the book and the note: %+v", len(got), got)
	}
	if got[0].ChunkID != "1" || got[1].ChunkID != "2" || got[2].ChunkID != "3" {
		t.Errorf("got %+v, want the book's two best and the note", got)
	}
}

func TestASectionIsTheFirstOfWhatADocumentAnswersWith(t *testing.T) {
	// The section ranks lower in the fused order than the search result that mentions
	// the words most often, and both are returned.
	fused := []domain.SearchResult{
		{ChunkID: "2", Path: "book.epub", Start: 90, Length: 10},
		{ChunkID: "1", Path: "book.epub", Start: 0, Length: 10},
	}
	named := []domain.SearchResult{{ChunkID: "1", Path: "book.epub", Start: 0, Length: 10}}

	got := collapse(fused, []ParticipantResults{{Results: named, IsLeading: true}}, 2, 10)
	if len(got) != 2 {
		t.Fatalf("%d results, want the section and the passage: %+v", len(got), got)
	}
	if got[0].ChunkID != "1" || got[1].ChunkID != "2" {
		t.Errorf("got %+v, want the section first and the passage after it", got)
	}
}

func TestOnePlaceIsOneResultHoweverManyRowsStandThere(t *testing.T) {
	// A hit and the chunk enclosing it are two rows saying the same place.
	fused := []domain.SearchResult{
		{ChunkID: "7", Path: "book.epub", Start: 100, Length: 20},
		{ChunkID: "8", Path: "book.epub", Start: 100, Length: 20},
		{ChunkID: "9", Path: "book.epub", Start: 400, Length: 20},
	}

	got := collapse(fused, nil, 3, 10)
	if len(got) != 2 {
		t.Fatalf("%d passages, want the two places: %+v", len(got), got)
	}
	if got[0].Start != 100 || got[1].Start != 400 {
		t.Errorf("got %+v", got)
	}
}

func TestTheLimitIsWhatReachesBack(t *testing.T) {
	fused := []domain.SearchResult{
		{ChunkID: "1", Path: "a"},
		{ChunkID: "2", Path: "b"},
		{ChunkID: "3", Path: "c"},
	}
	if got := collapse(fused, nil, 1, 2); len(got) != 2 {
		t.Errorf("%d results for a limit of two: %+v", len(got), got)
	}
}
