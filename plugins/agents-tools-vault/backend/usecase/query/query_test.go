package query_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/query"
)

type stubQueryRunner struct {
	startFn  func(ctx context.Context, start host.SearchStart) (string, error)
	getFn    func(ctx context.Context, id string, read host.SearchRead) (host.SearchState, error)
	deleteFn func(ctx context.Context, id string) error
}

func (s *stubQueryRunner) StartSearch(ctx context.Context, start host.SearchStart) (string, error) {
	if s.startFn != nil {
		return s.startFn(ctx, start)
	}
	return "q1", nil
}

func (s *stubQueryRunner) GetSearch(ctx context.Context, id string, read host.SearchRead) (host.SearchState, error) {
	if s.getFn != nil {
		return s.getFn(ctx, id, read)
	}
	return host.SearchState{ID: id}, nil
}

func (s *stubQueryRunner) DeleteSearch(ctx context.Context, id string) error {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, id)
	}
	return nil
}

func TestStart(t *testing.T) {
	errStart := errors.New("start failed")
	errRead := errors.New("read failed")
	errDelete := errors.New("delete failed")

	t.Run("nil runner returns error", func(t *testing.T) {
		uc := query.New(nil)
		if _, err := uc.Start(t.Context(), query.StartRequest{Query: "tide"}); err == nil {
			t.Fatal("expected error for nil runner")
		}
	})

	t.Run("wraps StartSearch error", func(t *testing.T) {
		runner := &stubQueryRunner{
			startFn: func(_ context.Context, _ host.SearchStart) (string, error) {
				return "", errStart
			},
		}
		uc := query.New(runner)
		if _, err := uc.Start(t.Context(), query.StartRequest{Query: "tide"}); !errors.Is(err, errStart) {
			t.Fatalf("got error %v, want wrapped %v", err, errStart)
		}
	})

	t.Run("canceled context during GetSearch removes query and joins errors", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var deletedID string
		var deleteCtxErr error
		runner := &stubQueryRunner{
			startFn: func(_ context.Context, _ host.SearchStart) (string, error) {
				return "q-cancel", nil
			},
			getFn: func(_ context.Context, _ string, _ host.SearchRead) (host.SearchState, error) {
				cancel()
				return host.SearchState{}, ctx.Err()
			},
			deleteFn: func(dctx context.Context, id string) error {
				deletedID = id
				deleteCtxErr = dctx.Err()
				return errDelete
			},
		}
		uc := query.New(runner)
		_, err := uc.Start(ctx, query.StartRequest{Query: "tide"})
		if !errors.Is(err, context.Canceled) || !errors.Is(err, errDelete) {
			t.Fatalf("got error %v, want joined context.Canceled and %v", err, errDelete)
		}
		if deletedID != "q-cancel" || deleteCtxErr != nil {
			t.Fatalf("deletedID=%q deleteCtxErr=%v, want q-cancel and nil", deletedID, deleteCtxErr)
		}
	})

	t.Run("maps ErrSearchNotFound and generic GetSearch errors", func(t *testing.T) {
		runnerNotFound := &stubQueryRunner{
			getFn: func(_ context.Context, _ string, _ host.SearchRead) (host.SearchState, error) {
				return host.SearchState{}, host.ErrSearchNotFound
			},
		}
		uc := query.New(runnerNotFound)
		_, err := uc.Start(t.Context(), query.StartRequest{Query: "tide"})
		if err == nil || !strings.Contains(err.Error(), "no query q1") {
			t.Fatalf("got error %v, want no query message", err)
		}

		runnerErr := &stubQueryRunner{
			getFn: func(_ context.Context, _ string, _ host.SearchRead) (host.SearchState, error) {
				return host.SearchState{}, errRead
			},
		}
		ucErr := query.New(runnerErr)
		if _, err := ucErr.Start(t.Context(), query.StartRequest{Query: "tide"}); !errors.Is(err, errRead) {
			t.Fatalf("got error %v, want wrapped %v", err, errRead)
		}
	})

	t.Run("clamps wait bounds and formats running output, whole-file and passage results", func(t *testing.T) {
		var waits []time.Duration
		score := 0.95
		runner := &stubQueryRunner{
			getFn: func(_ context.Context, id string, read host.SearchRead) (host.SearchState, error) {
				waits = append(waits, read.Wait)
				return host.SearchState{
					ID:        id,
					IsRunning: true,
					IsPartial: true,
					Step:      "scanning",
					Warnings:  []host.SearchWarning{{Message: "searchQuery.functionWarning", Params: map[string]string{"function": "shelved"}}},
					Errors:    []host.SearchProblem{{Line: 1, Column: 2, Message: "bad", Suggestion: "fix"}},
					Results: []host.SearchResult{
						{Path: "notes/a.md", Kind: "note", Title: "A", PlaceLabel: "p1", Text: "hit", Start: 4, Length: 3, Score: &score, IsWholeFile: false},
						{Path: "books/b.pdf", Kind: "pdf", Title: "B", IsWholeFile: true},
					},
					NextPageToken: "tok2",
					TotalResults:  2,
				}, nil
			},
		}
		uc := query.New(runner)

		neg := -5.0
		high := 99.0
		mid := 2.5
		if _, err := uc.Start(t.Context(), query.StartRequest{Query: "tide", Wait: nil}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, err := uc.Start(t.Context(), query.StartRequest{Query: "tide", Wait: &neg}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, err := uc.Start(t.Context(), query.StartRequest{Query: "tide", Wait: &high}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out, err := uc.Start(t.Context(), query.StartRequest{Query: "tide", Wait: &mid})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		wantWaits := []time.Duration{20 * time.Second, 0, 20 * time.Second, 2500 * time.Millisecond}
		for i, want := range wantWaits {
			if waits[i] != want {
				t.Errorf("waits[%d] = %v, want %v", i, waits[i], want)
			}
		}
		if !out.IsRunning || !strings.Contains(out.Message, "library_query_results") {
			t.Fatalf("unexpected running output: %+v", out)
		}
		if len(out.Results) != 2 ||
			out.Results[0].URI != "numen:notes%2Fa.md?start=4&length=3" ||
			out.Results[1].URI != "numen:books%2Fb.pdf" {
			t.Fatalf("unexpected results: %+v", out.Results)
		}
		if len(out.Errors) != 1 || out.Errors[0].Suggestion != "fix" || !slices.Equal(out.Warnings, []string{"shelved: the results may be incomplete or out of date"}) {
			t.Fatalf("unexpected errors/warnings: %+v", out)
		}
	})
}

func TestGetResults(t *testing.T) {
	t.Run("nil runner returns error", func(t *testing.T) {
		uc := query.New(nil)
		if _, err := uc.GetResults(t.Context(), query.ResultsRequest{ID: "q1"}); err == nil {
			t.Fatal("expected error for nil runner")
		}
	})

	t.Run("propagates not-found error", func(t *testing.T) {
		runner := &stubQueryRunner{
			getFn: func(_ context.Context, _ string, _ host.SearchRead) (host.SearchState, error) {
				return host.SearchState{}, host.ErrSearchNotFound
			},
		}
		uc := query.New(runner)
		_, err := uc.GetResults(t.Context(), query.ResultsRequest{ID: "q9"})
		if err == nil || !strings.Contains(err.Error(), "no query q9") {
			t.Fatalf("got error %v, want no query q9", err)
		}
	})

	t.Run("passes page token and returns finished output with empty message", func(t *testing.T) {
		var gotToken string
		runner := &stubQueryRunner{
			getFn: func(_ context.Context, id string, read host.SearchRead) (host.SearchState, error) {
				gotToken = read.PageToken
				return host.SearchState{ID: id, IsRunning: false, TotalResults: 1}, nil
			},
		}
		uc := query.New(runner)
		out, err := uc.GetResults(t.Context(), query.ResultsRequest{ID: "q1", PageToken: "page-2"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotToken != "page-2" || out.Message != "" || out.TotalResults != 1 {
			t.Fatalf("gotToken=%q out=%+v", gotToken, out)
		}
	})
}
