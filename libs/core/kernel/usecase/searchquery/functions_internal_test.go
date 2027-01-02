package searchquery

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func newStubCalls(functions SearchFunctions) *functionCalls {
	return newFunctionCalls(functions, domain.Vault{ID: "v1"}, searchquery.Query{
		Calls: []searchquery.Call{
			{PluginID: "p1", Function: "fnA", IsPositive: true},
			{PluginID: "p1", Function: "fnB", IsPositive: false},
		},
	}, searchquery.Limits{MaxDocuments: 2}, "g1")
}

func TestWarningsDistinguishFunctionAndMessage(t *testing.T) {
	calls := newStubCalls(nil)
	calls.addWarning("fnA", "note")
	calls.addWarning("fnB", "note")
	calls.addWarning("fnA", "other")
	calls.addWarning("fnA", "note")
	if len(calls.warning) != 3 {
		t.Errorf("warnings = %v, want three distinct pairs", calls.warning)
	}
}

func TestFindSkipsNegativeCallsAndRetainsOverflowWarnings(t *testing.T) {
	calls := newStubCalls(&stubSearchFunctions{findFn: func(_ context.Context, call searchquery.FunctionCall, _ int) (searchquery.FunctionAnswer, error) {
		if call.Function == "fnB" {
			t.Fatal("negative call was asked for documents")
		}
		return searchquery.FunctionAnswer{Paths: []string{"a", "b", "c"}, Warning: "partial"}, nil
	}})
	if err := calls.find(t.Context()); err != nil || len(calls.found) != 0 || len(calls.warning) != 1 || calls.warning[0].Message != "partial" {
		t.Errorf("find = %v, paths = %v, warnings = %v", err, calls.found, calls.warning)
	}
}

func TestFindNeedsThePluginFunctions(t *testing.T) {
	t.Parallel()
	if err := newStubCalls(nil).find(t.Context()); !errors.Is(err, ErrNoFunctions) {
		t.Fatalf("find = %v, want ErrNoFunctions", err)
	}
}

func TestFindReportsInvalidArgumentsAsAProblemOfTheQuery(t *testing.T) {
	t.Parallel()
	calls := newStubCalls(&stubSearchFunctions{
		findFn: func(_ context.Context, _ searchquery.FunctionCall, _ int) (searchquery.FunctionAnswer, error) {
			return searchquery.FunctionAnswer{}, &searchquery.FunctionArgumentsError{Message: "searchQuery.takesArguments"}
		},
	})
	if parseErr, ok := errors.AsType[*searchquery.ParseError](calls.find(t.Context())); !ok || parseErr == nil {
		t.Fatal("find returned no ParseError")
	}
}

func TestAnErrorAfterACancellationIsTheCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := newStubCalls(nil).getError(ctx, 0, errors.New("boom")); !errors.Is(err, context.Canceled) {
		t.Fatalf("getError = %v, want context.Canceled", err)
	}
}

func TestMatchAsksOnceForThePathsThatFindDidNotReturn(t *testing.T) {
	t.Parallel()
	var matched [][]string
	calls := newStubCalls(&stubSearchFunctions{
		findFn: func(_ context.Context, _ searchquery.FunctionCall, limit int) (searchquery.FunctionAnswer, error) {
			if limit != 3 {
				t.Errorf("the limit of find = %d, want 3", limit)
			}
			return searchquery.FunctionAnswer{Paths: []string{"a.md"}, Warning: "note"}, nil
		},
		matchFn: func(_ context.Context, _ searchquery.FunctionCall, paths []string) (searchquery.FunctionAnswer, error) {
			matched = append(matched, paths)
			return searchquery.FunctionAnswer{Paths: []string{"b.md", "unasked.md"}, Warning: "warn"}, nil
		},
	})
	if err := calls.find(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, paths := range [][]string{{"a.md", "b.md", "b.md"}, {"a.md", "b.md"}} {
		if err := calls.match(t.Context(), paths); err != nil {
			t.Fatal(err)
		}
	}
	if len(matched) != 1 || !slices.Equal(matched[0], []string{"a.md", "b.md"}) {
		t.Errorf("match asked for %v, want a.md and b.md once", matched)
	}

	calls.addWarning("fnA", "note")
	calls.addWarning("fnA", "")
	if len(calls.warning) != 2 {
		t.Errorf("warnings = %v, want one of find and one of match", calls.warning)
	}
	for path, want := range map[string][]bool{
		"a.md":       {true, false},
		"b.md":       {false, true},
		"unasked.md": {false, false},
	} {
		if got := calls.withCalls(searchquery.Document{Path: path}).MatchedCalls; !slices.Equal(got, want) {
			t.Errorf("the calls that match %s = %v, want %v", path, got, want)
		}
	}
}
