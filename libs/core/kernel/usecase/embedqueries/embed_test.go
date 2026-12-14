package embedqueries

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
)

// queriesOnly makes the vectors of queries and counts them.
type queriesOnly struct{ calls, asked int }

func (q *queriesOnly) EmbedQueries(_ context.Context, texts []string) ([][]float32, error) {
	q.calls++
	q.asked += len(texts)
	return make([][]float32, len(texts)), nil
}

func describeSource() searchsource.Description {
	return searchsource.Description{Name: "m", SourceRecipe: "p|m|4", Width: 4}
}

func TestEmbedTextsAsksTheQueriesOfTheSourceAndNamesItsRecipe(t *testing.T) {
	queries := &queriesOnly{}
	got, err := New(queries).EmbedTexts(t.Context(), describeSource, []string{"entropy", "heat"})
	if err != nil {
		t.Fatal(err)
	}
	if queries.asked != 2 || len(got.Vectors) != 2 || got.Recipe != describeSource().Recipe() {
		t.Errorf("asked %d queries for %+v", queries.asked, got)
	}
}

func TestEmbedTextsRefusesMoreTextsThanOneCallEmbeds(t *testing.T) {
	texts := make([]string, plugin.MaxEmbeddedTexts+1)
	if _, err := New(&queriesOnly{}).EmbedTexts(t.Context(), describeSource, texts); !errors.Is(err, plugin.ErrLimitExceeded) {
		t.Errorf("err = %v, want ErrLimitExceeded", err)
	}
}

func TestEmbedTextsOfNoTextNamesTheRecipeWithoutAskingTheSource(t *testing.T) {
	queries := &queriesOnly{}
	got, err := New(queries).EmbedTexts(t.Context(), describeSource, nil)
	if err != nil {
		t.Fatal(err)
	}
	if queries.calls != 0 || got.Recipe != describeSource().Recipe() || got.Vectors != nil {
		t.Errorf("source asked %d times for %+v, want no call and the recipe alone", queries.calls, got)
	}
}

// failingQueries fails every embedding.
type failingQueries struct{ err error }

func (q failingQueries) EmbedQueries(context.Context, []string) ([][]float32, error) {
	return nil, q.err
}

func TestEmbedTextsReturnsTheEndOfTheCallerInsteadOfAFailedEmbedding(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := New(failingQueries{err: errors.New("the model stopped")}).EmbedTexts(ctx, describeSource, []string{"entropy"})

	if !errors.Is(err, context.Canceled) || errors.Is(err, plugin.ErrEmbeddingFailed) {
		t.Errorf("err = %v, want context.Canceled alone", err)
	}
}

func TestEmbedTextsReportsAFailedEmbeddingWhileTheCallerWaits(t *testing.T) {
	stopped := errors.New("the model stopped")

	_, err := New(failingQueries{err: stopped}).EmbedTexts(t.Context(), describeSource, []string{"entropy"})

	if !errors.Is(err, plugin.ErrEmbeddingFailed) || !errors.Is(err, stopped) {
		t.Errorf("err = %v, want ErrEmbeddingFailed with %v", err, stopped)
	}
}
