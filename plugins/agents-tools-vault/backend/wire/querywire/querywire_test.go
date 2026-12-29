package querywire_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/query"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/querywire"
)

type stubQueryRunner struct{}

func (s *stubQueryRunner) StartSearch(_ context.Context, _ host.SearchStart) (string, error) {
	return "q1", nil
}

func (s *stubQueryRunner) GetSearch(_ context.Context, id string, _ host.SearchRead) (host.SearchState, error) {
	score := 0.8
	return host.SearchState{
		ID:           id,
		Step:         "done",
		Results:      []host.SearchResult{{Path: "notes/a.md", Title: "A", Text: "hit", Start: 0, Length: 3, Score: &score}},
		Errors:       []host.SearchProblem{{Line: 1, Column: 1, Message: "warn", Suggestion: "try"}},
		Warnings:     []host.SearchWarning{{Message: "w1"}},
		TotalResults: 1,
	}, nil
}

func (s *stubQueryRunner) DeleteSearch(_ context.Context, _ string) error { return nil }

func TestQueryWireHandlers(t *testing.T) {
	ucNil := query.New(nil)
	if _, err := querywire.StartQuery(t.Context(), ucNil, api.QueryInput{Query: "tide"}); err == nil {
		t.Fatal("expected error for nil runner in StartQuery")
	}
	if _, err := querywire.ReadResults(t.Context(), ucNil, api.QueryResultsInput{ID: "q1"}); err == nil {
		t.Fatal("expected error for nil runner in ReadResults")
	}

	uc := query.New(&stubQueryRunner{})
	startOut, err := querywire.StartQuery(t.Context(), uc, api.QueryInput{Query: "tide"})
	if err != nil || startOut.ID != "q1" || len(startOut.Results) != 1 || len(startOut.Errors) != 1 || startOut.Progress.Step != "done" {
		t.Fatalf("StartQuery = (%+v, %v)", startOut, err)
	}

	readOut, err := querywire.ReadResults(t.Context(), uc, api.QueryResultsInput{ID: "q1"})
	if err != nil || readOut.ID != "q1" || len(readOut.Results) != 1 {
		t.Fatalf("ReadResults = (%+v, %v)", readOut, err)
	}
}
