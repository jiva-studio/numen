package todo

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// grammarCase is a line and what the backend reads in it. The editor of the plugin reads the same
// file (frontend/editor/lib/taskLine.test.ts), so the two readers of the grammar cannot drift.
type grammarCase struct {
	Name   string `json:"name"`
	Line   string `json:"line"`
	IsTask bool   `json:"isTask"`
	Status Status `json:"status"`
	Values struct {
		Priority   string   `json:"priority"`
		Due        string   `json:"due"`
		DoneOn     string   `json:"doneOn"`
		Recurrence string   `json:"recurrence"`
		Projects   []string `json:"projects"`
		Contexts   []string `json:"contexts"`
	} `json:"values"`
}

func readGrammarCases(t *testing.T) []grammarCase {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/grammar/line-fields.json")
	if err != nil {
		t.Fatalf("read the grammar cases: %v", err)
	}
	var cases []grammarCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("decode the grammar cases: %v", err)
	}
	return cases
}

func TestParseNoteReadsTheLinesOfTheGrammarCases(t *testing.T) {
	for _, tc := range readGrammarCases(t) {
		t.Run(tc.Name, func(t *testing.T) {
			tasks := parse(t, []byte(tc.Line))
			if !tc.IsTask {
				if len(tasks) != 0 {
					t.Fatalf("tasks = %v, want none", tasks)
				}
				return
			}
			if len(tasks) != 1 {
				t.Fatalf("tasks = %d, want 1", len(tasks))
			}
			got := tasks[0]
			if got.Status != tc.Status {
				t.Errorf("status = %q, want %q", got.Status, tc.Status)
			}
			if got.Priority != tc.Values.Priority || got.Due != tc.Values.Due ||
				got.DoneOn != tc.Values.DoneOn || got.Recurrence != tc.Values.Recurrence {
				t.Errorf("priority, due, doneOn, recurrence = %q, %q, %q, %q; want %q, %q, %q, %q",
					got.Priority, got.Due, got.DoneOn, got.Recurrence,
					tc.Values.Priority, tc.Values.Due, tc.Values.DoneOn, tc.Values.Recurrence)
			}
			if !reflect.DeepEqual(nonNil(got.Projects), nonNil(tc.Values.Projects)) ||
				!reflect.DeepEqual(nonNil(got.Contexts), nonNil(tc.Values.Contexts)) {
				t.Errorf("projects, contexts = %v, %v; want %v, %v",
					got.Projects, got.Contexts, tc.Values.Projects, tc.Values.Contexts)
			}
		})
	}
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
