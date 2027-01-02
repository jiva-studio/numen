package searchquery

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestGetBestSimilarityReadsTheVectorsOfTheSameSize(t *testing.T) {
	t.Parallel()
	query := []float32{1, 0, 0, 0}
	vectors := map[domain.ChunkID][]byte{
		"short": {127, 0},
		"low":   {0, 127, 0, 0},
		"high":  {127, 0, 0, 0},
		"mid":   {90, 90, 0, 0},
	}
	if got := getBestSimilarity(query, []domain.ChunkID{"missing", "short"}, vectors); got != nil {
		t.Errorf("getBestSimilarity = %v, want none", *got)
	}
	got := getBestSimilarity(query, []domain.ChunkID{"low", "high", "mid"}, vectors)
	if got == nil || *got < 0.99 {
		t.Errorf("getBestSimilarity = %v, want about 1", got)
	}
}

func TestGetBestWordScoreReturnsTheHighestOfNegativeScores(t *testing.T) {
	t.Parallel()
	if got := getBestWordScore([]domain.ChunkID{"a"}, map[domain.ChunkID]float64{}); got != nil {
		t.Errorf("getBestWordScore = %v, want none", *got)
	}
	got := getBestWordScore([]domain.ChunkID{"a", "b", "c"}, map[domain.ChunkID]float64{"a": -5.0, "b": -2.0, "c": -3.5})
	if got == nil || *got != -2.0 {
		t.Errorf("getBestWordScore = %v, want -2", got)
	}
}

func newMeaningAndWordsEvaluation() *searchquery.Evaluation {
	return &searchquery.Evaluation{
		Vault: domain.Vault{ID: "v1"},
		Query: searchquery.Query{
			Conditions: []searchquery.Condition{
				{IsMeaning: true, Text: "m"},
				{IsMeaning: false, Text: "w"},
			},
		},
	}
}

func TestScoreOfNoCandidateOrNoConditionIsEmpty(t *testing.T) {
	t.Parallel()
	s := scorer{req: &searchquery.Evaluation{}}
	scores, err := s.score(t.Context(), nil, nil, nil)
	if err != nil || len(scores) != 0 {
		t.Errorf("score of no candidate = (%v, %v)", scores, err)
	}
	scores, err = s.score(t.Context(), []domain.SearchResult{{ChunkID: "c1"}}, nil, nil)
	if err != nil || len(scores) != 1 || len(scores[0]) != 0 {
		t.Errorf("score of no condition = (%v, %v)", scores, err)
	}
}

func TestScoreReturnsTheErrorOfTheIndex(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	for name, c := range map[string]struct {
		scorer  scorer
		vectors map[int][]float32
	}{
		"small chunks":   {scorer{places: &stubChunkPlaces{smallsErr: boom}}, nil},
		"stored vectors": {scorer{places: &stubChunkPlaces{vectorsErr: boom}}, map[int][]float32{0: {1, 0, 0, 0}}},
		"word scores": {scorer{
			places:  &stubChunkPlaces{},
			matcher: &stubWordMatcher{matched: []bool{true}},
			words:   &stubWordQueries{scoresErr: boom},
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.scorer.req = newMeaningAndWordsEvaluation()
			if _, err := c.scorer.score(t.Context(), []domain.SearchResult{{ChunkID: "c1"}}, nil, c.vectors); !errors.Is(err, boom) {
				t.Errorf("score = %v, want boom", err)
			}
		})
	}
}

func TestScoreReportsInvalidWordsAsAProblemOfTheQuery(t *testing.T) {
	t.Parallel()
	s := scorer{
		places:  &stubChunkPlaces{},
		matcher: &stubWordMatcher{err: source.ErrInvalidWords},
		words:   &stubWordQueries{},
		req:     newMeaningAndWordsEvaluation(),
	}
	_, err := s.score(t.Context(), []domain.SearchResult{{ChunkID: "c1"}}, map[string]fileText{}, nil)
	if parseErr, ok := errors.AsType[*searchquery.ParseError](err); !ok || parseErr == nil {
		t.Fatalf("score = %v, want a ParseError", err)
	}
}

func TestScoringRejectsUnrelatedAndDuplicateSmallChunks(t *testing.T) {
	s := scorer{places: &stubChunkPlaces{smalls: []source.SmallChunk{
		{Chunk: "c", Small: "c"}, {Chunk: "c", Small: "s"}, {Chunk: "other", Small: "x"},
	}}, req: newMeaningAndWordsEvaluation()}
	got, err := s.listSmalls(t.Context(), []domain.SearchResult{{ChunkID: "c"}})
	if err != nil || len(got) != 1 || len(got[0]) != 2 || got[0][0] != "c" || got[0][1] != "s" {
		t.Errorf("small chunks = %v, %v, want [c s]", got, err)
	}
}

func TestScoreOfAChunkIsTheBestOfItsSmallChunks(t *testing.T) {
	t.Parallel()
	s := scorer{
		places: &stubChunkPlaces{
			smalls: []source.SmallChunk{
				{Chunk: "c1", Small: "c1"},
				{Chunk: "c1", Small: "s1"},
				{Chunk: "unknown", Small: "s2"},
			},
			vectors: []source.StoredVector{
				{Chunk: "c1", Vector: []byte{0, 127, 0, 0}},
				{Chunk: "s1", Vector: []byte{127, 0, 0, 0}},
			},
		},
		matcher: &stubWordMatcher{matched: []bool{true}},
		words:   &stubWordQueries{scores: map[domain.ChunkID]float64{"c1": 1.0, "s1": 4.5}},
		req:     newMeaningAndWordsEvaluation(),
	}
	scores, err := s.score(
		t.Context(),
		[]domain.SearchResult{{ChunkID: "c1", Path: "a.md", Start: 0, Length: 4}, {ChunkID: "c2", Path: "a.md"}},
		map[string]fileText{"a.md": {prose: "word"}},
		map[int][]float32{0: {1, 0, 0, 0}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if scores[0][0].IsMatch || scores[0][0].WordScore != nil || scores[0][0].Similarity == nil || *scores[0][0].Similarity < 0.99 {
		t.Errorf("similarity of c1 = %v, want about 1", scores[0][0].Similarity)
	}
	if !scores[0][1].IsMatch || scores[0][1].WordScore == nil || *scores[0][1].WordScore != 4.5 {
		t.Errorf("word score of c1 = %+v, want a match with 4.5", scores[0][1])
	}
	if scores[1][1].IsMatch || scores[1][1].WordScore != nil {
		t.Errorf("word score of c2 = %+v, want no match", scores[1][1])
	}
}
