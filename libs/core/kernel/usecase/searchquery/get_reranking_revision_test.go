package searchquery_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
)

type rerankRows struct {
	rows []modelcall.Row
	err  error
}

func (r *rerankRows) ListRows(string, string) ([]modelcall.Row, error) { return r.rows, r.err }

func TestTheRerankingRevisionChangesWithTheServices(t *testing.T) {
	rows := &rerankRows{}
	runs := searchquery.NewSearchRuns(searchquery.Deps{Rows: rows})
	read := func() string {
		t.Helper()
		revision, err := runs.Reranking.Execute()
		if err != nil {
			t.Fatal(err)
		}
		return revision
	}
	if got := read(); got != "" {
		t.Errorf("revision with no service = %q, want empty", got)
	}
	first := modelcall.Row{ConnectionID: "a", ConnectionName: "Local"}
	second := modelcall.Row{ConnectionID: "b"}
	seen := map[string]bool{}
	for name, list := range map[string][]modelcall.Row{
		"one service":   {first},
		"another":       {second},
		"two":           {first, second},
		"another order": {second, first},
		"other options": {{ConnectionID: "a", Options: map[string]string{"model": "large"}}},
	} {
		rows.rows = list
		got := read()
		if got == "" || seen[got] || got != read() {
			t.Errorf("%s: revision = %q, want a stable revision of its own", name, got)
		}
		seen[got] = true
	}
	renamed := first
	renamed.ConnectionName = "Renamed"
	rows.rows = []modelcall.Row{renamed}
	if got := read(); !seen[got] {
		t.Errorf("revision after a rename = %q, want the revision of the same service", got)
	}
	failure := errors.New("settings unavailable")
	rows.err = failure
	if _, err := runs.Reranking.Execute(); !errors.Is(err, failure) {
		t.Errorf("Execute = %v, want %v", err, failure)
	}
}
