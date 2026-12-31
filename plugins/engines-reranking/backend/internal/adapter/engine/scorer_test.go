package engine

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/performance"
	"github.com/jiva-studio/numen/libs/shared/tokenizer"
	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/domain/profile"
)

func sigmoid(logit float64) float64 { return 1 / (1 + math.Exp(-logit)) }

func TestReadScoresAppliesSigmoid(t *testing.T) {
	scores, err := readScores([]float32{0, 2.5, -1.25}, []int64{3, 1})

	if err != nil {
		t.Fatal(err)
	}
	want := []float64{0.5, sigmoid(2.5), sigmoid(-1.25)}
	if len(scores) != len(want) {
		t.Fatalf("scores = %v, want %v", scores, want)
	}
	for i := range want {
		if math.Abs(float64(scores[i])-want[i]) > 1e-6 {
			t.Errorf("score %d = %v, want %v", i, scores[i], want[i])
		}
	}
}

func TestReadScoresRejectsMoreThanOneLogit(t *testing.T) {
	for name, shape := range map[string][]int64{
		"two labels":    {2, 2},
		"three labels":  {1, 3},
		"no label axis": {4},
	} {
		if _, err := readScores([]float32{0.1, 0.2, 0.3, 0.4}[:shapeSize(shape)], shape); err == nil {
			t.Errorf("%s: readScores accepted the shape %v", name, shape)
		}
	}
}

func TestReadScoresRejectsLogitsThatDoNotFitTheShape(t *testing.T) {
	if _, err := readScores([]float32{0.1, 0.2}, []int64{3, 1}); err == nil {
		t.Error("readScores accepted 2 logits for 3 rows")
	}
}

func TestReadScoresRejectsOneMissingLogit(t *testing.T) {
	_, err := readScores([]float32{0.1}, []int64{2, 1})
	if err == nil || !strings.Contains(err.Error(), "2 pairs") {
		t.Errorf("error = %v, want the number of pairs", err)
	}
}

func TestScorePairsBatchesAtMostEightPairs(t *testing.T) {
	pairs := make([]tokenizer.Encoding, 9)
	for i := range pairs {
		pairs[i].IDs = make([]int, 9-i)
	}
	var sizes []int
	pass := func(_ context.Context, batch []tokenizer.Encoding) ([]float32, error) {
		if len(batch) == 0 || len(sizes) >= 2 {
			t.Fatalf("unexpected batch of %d after %v", len(batch), sizes)
		}
		sizes = append(sizes, len(batch))
		scores := make([]float32, len(batch))
		for i, pair := range batch {
			scores[i] = float32(len(pair.IDs))
		}
		return scores, nil
	}
	scores, err := scorePairs(t.Context(), pairs, 512, pass)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sizes, []int{8, 1}) {
		t.Errorf("batch sizes = %v, want [8 1]", sizes)
	}
	if !slices.Equal(scores, []float32{9, 8, 7, 6, 5, 4, 3, 2, 1}) {
		t.Errorf("scores = %v, want the original document order", scores)
	}
}

func TestScorePairsLimitsTheBatchByThePaddedLength(t *testing.T) {
	for _, tc := range []struct {
		length int
		want   []int
	}{
		{64, []int{8}}, {128, []int{8}}, {256, []int{8}},
		{512, []int{8}}, {513, []int{2, 2, 2, 2}}, {1024, []int{2, 2, 2, 2}},
	} {
		pairs := make([]tokenizer.Encoding, 8)
		for i := range pairs {
			pairs[i].IDs = make([]int, tc.length)
		}
		var sizes []int
		_, err := scorePairs(t.Context(), pairs, 1024, func(_ context.Context, batch []tokenizer.Encoding) ([]float32, error) {
			if len(batch) == 0 || len(sizes) >= len(tc.want) {
				t.Fatalf("length %d: unexpected batch of %d after %v", tc.length, len(batch), sizes)
			}
			sizes = append(sizes, len(batch))
			return make([]float32, len(batch)), nil
		})
		if err != nil || !slices.Equal(sizes, tc.want) {
			t.Errorf("length %d: batch sizes = %v, error = %v, want %v", tc.length, sizes, err, tc.want)
		}
	}
}

func TestPadBatchRoundsTheLongestPairToTheNextBucket(t *testing.T) {
	pool := newPaddingPool()
	for _, tc := range []struct {
		length, limit, want int
	}{
		{64, 1024, 64}, {65, 1024, 128}, {128, 1024, 128}, {129, 1024, 256},
		{256, 1024, 256}, {257, 1024, 512}, {512, 1024, 512}, {513, 1024, 1024},
		{513, 768, 768}, {1024, 1536, 1024}, {1025, 1536, 1536},
	} {
		pairs := []tokenizer.Encoding{{IDs: []int{9}}, {IDs: make([]int, tc.length)}}
		rows, seq, padded := padBatch(pool, pairs, 7, tc.limit)
		if rows != 2 || seq != tc.want || len(padded.ids) != 2*tc.want {
			t.Fatalf("length %d, limit %d: got %d rows of %d, want 2 rows of %d", tc.length, tc.limit, rows, seq, tc.want)
		}
		if padded.ids[seq-1] != 7 || padded.mask[seq-1] != 0 || padded.mask[seq] != 1 {
			t.Errorf("length %d: padding crossed the row boundary", tc.length)
		}
		pool.Put(padded)
	}
}

func TestAttentionBudgetAtTheProfileLimit(t *testing.T) {
	if !isWithinBudget(8, 512, 512, 8) || isWithinBudget(8, 513, 513, 8) {
		t.Error("eight pairs fit at 512 tokens and exceed the budget at 513")
	}
}

func TestPadBatchClearsThePreviousTokenTypesAndFillsEveryRow(t *testing.T) {
	pool := newPaddingPool()
	pairs := []tokenizer.Encoding{
		{IDs: []int{4, 5, 6}, TypeIDs: []int{0, 1, 1}},
		{IDs: []int{8, 9}, TypeIDs: []int{1, 1}},
	}
	_, seq, first := padBatch(pool, pairs, 7, 512)
	if !slices.Equal(first.ids[:4], []int64{4, 5, 6, 7}) || !slices.Equal(first.types[:4], []int64{0, 1, 1, 0}) {
		t.Errorf("first row: ids %v, types %v", first.ids[:4], first.types[:4])
	}
	if !slices.Equal(first.ids[seq:seq+3], []int64{8, 9, 7}) || !slices.Equal(first.types[seq:seq+3], []int64{1, 1, 0}) {
		t.Errorf("second row: ids %v, types %v", first.ids[seq:seq+3], first.types[seq:seq+3])
	}
	pool.Put(first)
	_, _, next := padBatch(pool, []tokenizer.Encoding{{IDs: []int{3}}}, 7, 512)
	if !slices.Equal(next.mask[:3], []int64{1, 0, 0}) || !slices.Equal(next.types[:3], []int64{0, 0, 0}) {
		t.Errorf("reused row: mask %v, types %v", next.mask[:3], next.types[:3])
	}
}

func TestPadBatchAcceptsAnEmptyPoolAndAReusedRow(t *testing.T) {
	pool := &sync.Pool{}
	pairs := []tokenizer.Encoding{{IDs: []int{4}}}
	_, seq, initial := padBatch(pool, pairs, 7, 512)
	if len(initial.ids) != seq || initial.ids[0] != 4 {
		t.Fatalf("empty pool gave %v for a row of %d tokens", initial.ids, seq)
	}
	firstID := &initial.ids[0]
	pool.New = func() any { return initial }
	_, _, reused := padBatch(pool, pairs, 7, 512)
	if reused != initial || &reused.ids[0] != firstID {
		t.Error("a row of the same length lost its backing storage")
	}
}

func TestScorePairsBatchesByLengthAndKeepsTiesInDocumentOrder(t *testing.T) {
	pairs := []tokenizer.Encoding{
		{IDs: make([]int, 513)}, {IDs: []int{2}}, {IDs: []int{3}}, {IDs: make([]int, 512)},
	}
	pairs[0].IDs[0], pairs[3].IDs[0] = 1, 4
	var batches [][]int
	scores, err := scorePairs(t.Context(), pairs, 1024, func(_ context.Context, batch []tokenizer.Encoding) ([]float32, error) {
		ids := make([]int, len(batch))
		out := make([]float32, len(batch))
		for i, pair := range batch {
			ids[i] = pair.IDs[0]
			out[i] = float32(ids[i])
		}
		batches = append(batches, ids)
		return out, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 2 || !slices.Equal(batches[0], []int{2, 3, 4}) || !slices.Equal(batches[1], []int{1}) {
		t.Errorf("batches = %v, want [[2 3 4] [1]]", batches)
	}
	if !slices.Equal(scores, []float32{1, 2, 3, 4}) {
		t.Errorf("scores = %v, want the document order", scores)
	}
}

func TestScorePairsStopsOnFailure(t *testing.T) {
	pairs := []tokenizer.Encoding{{IDs: []int{1}}}
	failure := errors.New("model failed")
	_, err := scorePairs(t.Context(), pairs, 512, func(context.Context, []tokenizer.Encoding) ([]float32, error) {
		return nil, failure
	})
	if !errors.Is(err, failure) {
		t.Errorf("error = %v, want the model failure", err)
	}
	_, err = scorePairs(t.Context(), pairs, 512, func(context.Context, []tokenizer.Encoding) ([]float32, error) {
		return nil, nil
	})
	if err == nil {
		t.Error("a batch with no scores succeeded")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = scorePairs(ctx, pairs, 512, func(context.Context, []tokenizer.Encoding) ([]float32, error) {
		t.Error("the canceled request ran the model")
		return nil, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func shapeSize(shape []int64) int {
	size := 1
	for _, n := range shape {
		size *= int(n)
	}
	return size
}

func TestOpenRejectsAGraphWithAnUnknownInput(t *testing.T) {
	_, err := checkInputs("onnx-community/lantern-reranker", []string{inputIDs, attentionMask, "past_key_values.0.key"})

	if err == nil || !strings.Contains(err.Error(), "past_key_values.0.key") {
		t.Errorf("checkInputs error = %v, want one that names the input", err)
	}
}

func TestCheckInputsAcceptsTheTokensTheMaskAndTheTokenTypes(t *testing.T) {
	plain, err := checkInputs("owner/lantern-reranker", []string{inputIDs, attentionMask})
	if err != nil || plain.isTyped {
		t.Errorf("plain inputs = %+v, %v", plain, err)
	}

	typed, err := checkInputs("owner/lantern-reranker", []string{inputIDs, attentionMask, tokenTypeIDs})
	if err != nil || !typed.isTyped {
		t.Errorf("typed inputs = %+v, %v", typed, err)
	}

	for _, names := range [][]string{{inputIDs}, {attentionMask}} {
		if _, err := checkInputs("owner/lantern-reranker", names); err == nil {
			t.Errorf("checkInputs accepted %v", names)
		}
	}
}

func TestLoadPairTokenizerRejectsAFileWithoutAPairTemplate(t *testing.T) {
	_, err := loadPairTokenizer(filepath.Join("testdata", "no-pair-template.json"), 512)

	if err == nil || !strings.Contains(err.Error(), "tokenizer.json has no pair template") {
		t.Errorf("loadPairTokenizer error = %v, want tokenizer.json has no pair template", err)
	}
	if !errors.Is(err, tokenizer.ErrNoPairTemplate) {
		t.Errorf("loadPairTokenizer error = %v, want wrapped ErrNoPairTemplate", err)
	}
}

func TestEncodeTruncatesAPairToTheTokenLimitOfTheProfile(t *testing.T) {
	pairs, err := loadPairTokenizer(filepath.Join("testdata", "pair-template.json"), 9)
	if err != nil {
		t.Fatal(err)
	}
	if pairs.pad != 3 {
		t.Errorf("pad = %d, want 3", pairs.pad)
	}

	long := strings.Repeat("hello world abc ", 20)
	enc, err := pairs.encode(long, long)

	if err != nil {
		t.Fatal(err)
	}
	if len(enc.IDs) != 9 || len(enc.TypeIDs) != 9 {
		t.Errorf("encoded %d ids and %d type ids, want 9 of each", len(enc.IDs), len(enc.TypeIDs))
	}
	if enc.IDs[0] != 5 || enc.IDs[len(enc.IDs)-1] != 7 || slices.Index(enc.TypeIDs, 1) < 0 {
		t.Errorf("encoding %v %v is not <s> A </s></s> B </s> of the pair template", enc.IDs, enc.TypeIDs)
	}
}

func TestReadScoresShapeAndCountBoundaries(t *testing.T) {
	if _, err := readScores([]float32{0.1, 0.2}, []int64{2, 2}); err == nil {
		t.Error("readScores accepted shape [2 2] when len matched shape[0]")
	}
	if _, err := readScores([]float32{0.1}, []int64{3, 1}); err == nil {
		t.Error("readScores accepted 1 logit for shape [3 1]")
	}
}

func TestLoadPairTokenizerMissingFile(t *testing.T) {
	_, err := loadPairTokenizer(filepath.Join(t.TempDir(), "missing.json"), 64)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("error = %v, want os.ErrNotExist", err)
	}
}

func TestOpenReturnsLocateError(t *testing.T) {
	p := profile.Profile{
		ID:           "owner/broken",
		OnnxFile:     "m.onnx",
		Dependencies: map[string]string{tokenizerFile: "dep-tok"},
	}
	if _, err := Open(t.Context(), nil, p, Fetch{}, nil, performance.Compute{}); err == nil {
		t.Fatal("Open succeeded when Locate failed")
	}
}

func TestGetCacheRootEmptyWhenUnset(t *testing.T) {
	t.Setenv("NUMEN_SHARED_CACHE_DIR", "")
	if got := getCacheRoot(); got != "" {
		t.Errorf("getCacheRoot() = %q, want empty", got)
	}
}
