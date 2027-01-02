package searchquery

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/operationresult"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestPartialResultsHaveIndependentSlice(t *testing.T) {
	input := searchquery.SearchResults{Results: []searchquery.SearchResult{{Document: searchquery.Document{Path: "a.md"}}}}
	reportPartial(input, func(partial searchquery.SearchResults) { partial.Results[0].Document.Path = "b.md" })
	if input.Results[0].Document.Path != "a.md" {
		t.Errorf("source changed to %q", input.Results[0].Document.Path)
	}
}

func TestRerankWithoutUnitsSkipsReaders(t *testing.T) {
	stage := NewApplyStages(ApplyStagesDeps{})
	result, err := stage.rerank(t.Context(), domain.Vault{}, searchquery.SearchResults{}, searchquery.RerankStage{}, searchquery.Request{})
	if err != nil || len(result.Results) != 0 || len(result.Reranks) != 0 {
		t.Errorf("empty stage = %+v, %v", result, err)
	}
}

func TestSortStageRunsBeforeTop(t *testing.T) {
	t.Parallel()
	stages := NewApplyStages(ApplyStagesDeps{})
	query := searchquery.Query{Stages: []searchquery.Stage{
		{Kind: searchquery.StageSortBy, Sort: searchquery.SortStage{Key: searchquery.SortPath}},
		{Kind: searchquery.StageTop, Count: 1},
	}}
	results := searchquery.SearchResults{Results: []searchquery.SearchResult{
		{Document: searchquery.Document{Path: "b.md"}},
		{Document: searchquery.Document{Path: "a.md"}},
	}}
	got, err := stages.Execute(t.Context(), domain.Vault{}, query, results, searchquery.Request{})
	if err != nil || len(got.Results) != 1 || got.Results[0].Document.Path != "a.md" {
		t.Errorf("sorted top = %+v, %v", got, err)
	}
}

func TestRerankReadsEachFileOnceAndUsesWholeDocumentTitles(t *testing.T) {
	t.Parallel()
	files := &unitFiles{cache: map[string]fileText{}}
	var reads int
	files.readFile = func(context.Context, string) ([]byte, error) {
		reads++
		return []byte("heading\nbody"), nil
	}
	result := searchquery.SearchResult{Document: searchquery.Document{Path: "a.md", SourceKind: domain.KindNote}}
	for range 2 {
		got, err := files.read(t.Context(), result)
		if err != nil || got.prose != "heading\nbody" {
			t.Errorf("read = %+v, %v", got, err)
		}
	}
	if file, err := files.read(t.Context(), searchquery.SearchResult{Document: searchquery.Document{Path: "book.pdf", SourceKind: domain.KindFile}}); err != nil || file.isRead {
		t.Errorf("whole file = %v, %v, want no read", file, err)
	}
	if reads != 1 {
		t.Errorf("file reads = %d, want 1", reads)
	}
	stages := NewApplyStages(ApplyStagesDeps{Readers: &stubVaultReaders{reader: &stubVaultReader{
		files: map[string][]byte{"a.md": []byte("---\ntitle: A\n---\nbody")},
	}}})
	result.Document.Title = "A"
	results := searchquery.SearchResults{Results: []searchquery.SearchResult{
		result,
		{Document: searchquery.Document{Path: "book.pdf", Title: "Book", SourceKind: domain.KindFile}, Text: "excerpt"},
	}}
	texts, err := stages.readUnitTexts(t.Context(), domain.Vault{}, results, []searchquery.RerankUnit{
		{ResultIndex: 0, ChunkIndex: -1}, {ResultIndex: 1, ChunkIndex: -1},
	})
	if err != nil || !slices.Equal(texts, []string{"A\nbody", "Book\nexcerpt"}) {
		t.Errorf("rerank inputs = %v, %v", texts, err)
	}
}

func TestRerankPropagatesReaderFailuresWithThePath(t *testing.T) {
	t.Parallel()
	failure := errors.New("read failure")
	for name, deps := range map[string]ApplyStagesDeps{
		"vault": {Readers: &stubVaultReaders{err: failure}},
		"texts": {Readers: &stubVaultReaders{reader: &stubVaultReader{}}, Texts: &stubTextReaders{err: failure}},
		"file":  {Readers: &stubVaultReaders{reader: &stubVaultReader{errs: map[string]error{"a.md": failure}}}},
	} {
		stages := NewApplyStages(deps)
		results := searchquery.SearchResults{Results: []searchquery.SearchResult{{Document: searchquery.Document{Path: "a.md", SourceKind: domain.KindNote}}}}
		texts, err := stages.readUnitTexts(t.Context(), domain.Vault{}, results, []searchquery.RerankUnit{{ChunkIndex: -1}})
		if !errors.Is(err, failure) || texts != nil {
			t.Errorf("%s = %v, %v, want a reader failure", name, texts, err)
		}
		if name == "file" && err != nil && err.Error() != "read a.md: read failure" {
			t.Errorf("file error = %q, want the file path", err)
		}
	}
}

func TestRerankStagePropagatesFileErrorsAndReportsPartialResults(t *testing.T) {
	t.Parallel()
	failure := errors.New("vault unavailable")
	stages := NewApplyStages(ApplyStagesDeps{Readers: &stubVaultReaders{err: failure}})
	query := searchquery.Query{Stages: []searchquery.Stage{{Kind: searchquery.StageRerank}}}
	results := searchquery.SearchResults{Results: []searchquery.SearchResult{{Document: searchquery.Document{Path: "a.md", SourceKind: domain.KindNote}}}}
	var partial searchquery.SearchResults
	got, err := stages.Execute(t.Context(), domain.Vault{}, query, results, searchquery.Request{
		ReportPartial: func(r searchquery.SearchResults) { partial = r },
	})
	if !errors.Is(err, failure) || len(got.Results) != 0 || len(partial.Results) != 1 || partial.Results[0].Document.Path != "a.md" {
		t.Errorf("final = %+v, partial = %+v, err = %v", got, partial, err)
	}
}

func TestRerankUsesOnlyValidCachedScores(t *testing.T) {
	t.Parallel()
	scores, missing := getStoredScores([]string{"first", "second", "third", "fourth"}, map[string][]byte{
		"first":  operationresult.EncodeScore(0.75),
		"third":  {1, 2},
		"fourth": operationresult.EncodeScore(-0.25),
	})
	if !slices.Equal(scores, []float64{0.75, 0, 0, -0.25}) || !slices.Equal(missing, []int{1, 2}) {
		t.Errorf("cached scores = %v, missing = %v", scores, missing)
	}
}

func TestRerankFailuresPreserveTheConnectionAndReason(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		err             error
		message, reason string
	}{
		{errUnavailable, messageRerankUnavailable, errUnavailable.Error()},
		{&connection.StoppedError{Reason: "invalid key", Code: connection.FailureReasonRejectedKey}, "searchQuery.rerankFailed.rejectedKey", "invalid key"},
		{&connection.AllFailedError{Failures: []connection.Failure{
			{Reason: "busy"}, {Reason: "rate limit", Code: connection.FailureReasonRateLimited},
		}}, "searchQuery.rerankFailed.rateLimited", "rate limit"},
		{errors.New("timeout"), messageRerankFailed, "timeout"},
	} {
		got := newRerankFailure("test", test.err)
		if got.ConnectionName != "test" || got.Message != test.message || got.Reason != test.reason ||
			got.Params["name"] != "test" || (got.Message == messageRerankFailed && got.Params["reason"] != test.reason) {
			t.Errorf("failure = %+v, want %s, %s", got, test.message, test.reason)
		}
	}
}

func TestRerankFailureWithoutRows(t *testing.T) {
	failure := newRerankFailure("test", &connection.AllFailedError{})
	if failure.Message != messageRerankFailed || failure.Params["reason"] != failure.Reason {
		t.Errorf("failure = %+v, want generic rerank failure", failure)
	}
}

func TestRerankMessagesIdentifyTheFailureCodeOrSkippedRow(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		code           connection.FailureReason
		reason, suffix string
	}{
		{connection.FailureReasonPaymentRequired, "", "paymentRequired"},
		{connection.FailureReasonInvalidRequest, "", "invalidRequest"},
		{connection.FailureReasonUnavailable, connection.SkippedKeyMissing, "keyMissing"},
		{connection.FailureReasonUnavailable, connection.SkippedKeyStoreFailed, "keyStoreFailed"},
		{connection.FailureReasonUnavailable, connection.SkippedBusy, "busy"},
		{connection.FailureReasonUnavailable, connection.SkippedConnectionChanged, "connectionChanged"},
	} {
		if got := getRerankMessage(test.code, test.reason); got != "searchQuery.rerankFailed."+test.suffix {
			t.Errorf("code %v, reason %q = %q", test.code, test.reason, got)
		}
	}
}
