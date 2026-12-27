package tasktools_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
	"github.com/jiva-studio/numen/plugins/todos/backend/filter"
	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/complete"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/edit"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/query"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/today"
	"github.com/jiva-studio/numen/plugins/todos/backend/wire/tasktools"
)

type fixedClock struct{}

func (fixedClock) Now() time.Time {
	return time.Date(2026, time.November, 14, 12, 0, 0, 0, time.UTC)
}

// useCases is the use cases of one vault: it records the last call and answers it with the task, the refusal or the
// error.
type useCases struct {
	call    []any
	task    todo.Task
	refusal complete.Refusal
	err     error
}

func (u *useCases) GetScope(_ context.Context, vaultID string) (tasktools.Scope, error) {
	if vaultID != "notes" {
		return tasktools.Scope{}, errors.New("no vault " + vaultID)
	}
	return tasktools.Scope{Tasks: u, Editor: u, Completer: u}, nil
}

func (u *useCases) List(day string, f filter.Filter, limit int) query.TaskList {
	u.call = []any{day, f, limit}
	return query.TaskList{Tasks: []todo.Task{u.task}, Total: 4}
}

func (u *useCases) Find(context.Context, string, int, string) (todo.Task, error) {
	return u.task, u.err
}

func (u *useCases) Add(_ context.Context, path, text string) (todo.Task, error) {
	u.call = []any{"add", path, text}
	return u.task, u.err
}

func (u *useCases) Edit(_ context.Context, path string, line int, expected, text string) (todo.Task, error) {
	u.call = []any{"edit", path, line, expected, text}
	return u.task, u.err
}

func (u *useCases) Remove(_ context.Context, path string, line int, expected string) (todo.Task, error) {
	u.call = []any{"remove", path, line, expected}
	return u.task, u.err
}

func (u *useCases) Execute(_ context.Context, req complete.ListedRequest) (complete.Result, error) {
	u.call = []any{req}
	return complete.Result{Task: u.task, Refusal: u.refusal}, u.err
}

func newBankTask() todo.Task {
	return todo.Task{
		Path: "Home.md", Line: 2, Text: "call bank", Status: todo.StatusOpen, Due: "2026-11-10", Priority: "A",
		Projects: []string{"money"}, Contexts: []string{"phone"},
	}
}

const bankOutput = `{"path":"Home.md","line":2,"text":"call bank","status":"open","due":"2026-11-10","priority":"A","projects":["money"],"contexts":["phone"]}`

func invoke(t *testing.T, u *useCases, name, arguments string) (answer, failure string) {
	t.Helper()
	registry, err := tasktools.New(u, today.New(fixedClock{})).BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	res, err := registry.InvokeTool(t.Context(), tools.Call{Name: name, Arguments: []byte(arguments), VaultID: "notes"})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.GetResult().GetIsError() {
		return "", res.GetResult().GetText()
	}
	return string(res.GetResult().GetStructured()), ""
}

func requireJSON(t *testing.T, got, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal([]byte(got), &gotValue); err != nil {
		t.Fatalf("answer %q: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("answer = %s, want %s", got, want)
	}
}

func TestTaskListPassesEveryArgumentToTheFilter(t *testing.T) {
	open := []todo.Status{todo.StatusOpen}
	cases := []struct {
		name      string
		arguments string
		filter    filter.Filter
		limit     int
	}{
		{"open by default", `{}`, filter.Filter{Status: open}, 100},
		{"open", `{"status":"open"}`, filter.Filter{Status: open}, 100},
		{"done", `{"status":"done"}`, filter.Filter{Status: []todo.Status{todo.StatusDone}}, 100},
		{"all", `{"status":"all"}`, filter.Filter{Status: []todo.Status{todo.StatusOpen, todo.StatusDone, todo.StatusOther}}, 100},
		{"overdue", `{"due":"overdue"}`, filter.Filter{Status: open, Due: filter.DueOverdue}, 100},
		{"range", `{"due":"range","from":"2026-11-15","to":"2026-11-30"}`, filter.Filter{Status: open, Due: filter.DueRange, From: "2026-11-15", To: "2026-11-30"}, 100},
		{"project with its plus sign", `{"project":"+money"}`, filter.Filter{Status: open, Projects: []string{"money"}}, 100},
		{"context with its at sign", `{"context":"@phone"}`, filter.Filter{Status: open, Contexts: []string{"phone"}}, 100},
		{"priority in lower case", `{"priority":"a"}`, filter.Filter{Status: open, Priorities: []string{"A"}}, 100},
		{"folder and text", `{"path":"work/","text":"PLANTS"}`, filter.Filter{Status: open, Path: "work/", Text: "PLANTS"}, 100},
		{"limit", `{"limit":1}`, filter.Filter{Status: open}, 1},
		{"limit over the most", `{"limit":9999}`, filter.Filter{Status: open}, 500},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := &useCases{task: newBankTask()}

			answer, failure := invoke(t, u, "task_list", c.arguments)

			if want := []any{"2026-11-14", c.filter, c.limit}; failure != "" || !reflect.DeepEqual(u.call, want) {
				t.Errorf("listed with %+v, error %q, want %+v", u.call, failure, want)
			}
			requireJSON(t, answer, `{"tasks":[`+bankOutput+`],"total":4}`)
		})
	}
}

func TestTaskListRefusesInvalidFilters(t *testing.T) {
	cases := []struct {
		name      string
		arguments string
		want      string
	}{
		{"status", `{"status":"open+done"}`, `status "open+done" is not open, done or all`},
		{"due", `{"due":"soon"}`, `due "soon"`},
		{"priority", `{"priority":"1"}`, "A to Z"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := &useCases{}

			_, failure := invoke(t, u, "task_list", c.arguments)

			if !strings.Contains(failure, c.want) || u.call != nil {
				t.Errorf("error = %q after the call %v, want %q and no call", failure, u.call, c.want)
			}
		})
	}
}

func TestAWriteToolPassesItsArgumentsAndReturnsTheTask(t *testing.T) {
	cases := []struct {
		tool      string
		arguments string
		want      []any
	}{
		{"task_add", `{"path":"Home.md","text":"call bank"}`, []any{"add", "Home.md", "call bank"}},
		{
			"task_set_done", `{"path":"Home.md","line":2,"done":true,"expectedText":"call bank"}`,
			[]any{complete.ListedRequest{Path: "Home.md", Line: 2, ExpectedText: "call bank", IsDone: true}},
		},
		{
			"task_set_done", `{"path":"Home.md","line":2,"done":false,"expectedText":"call bank"}`,
			[]any{complete.ListedRequest{Path: "Home.md", Line: 2, ExpectedText: "call bank", IsDone: false}},
		},
		{"task_edit", `{"path":"Home.md","line":2,"text":"call bank","expectedText":"feed cat"}`, []any{"edit", "Home.md", 2, "feed cat", "call bank"}},
		{"task_remove", `{"path":"Home.md","line":2,"expectedText":"call bank"}`, []any{"remove", "Home.md", 2, "call bank"}},
	}
	for _, c := range cases {
		t.Run(c.tool, func(t *testing.T) {
			u := &useCases{task: newBankTask()}

			answer, failure := invoke(t, u, c.tool, c.arguments)

			if failure != "" || !reflect.DeepEqual(u.call, c.want) {
				t.Errorf("called with %+v, error %q, want %+v", u.call, failure, c.want)
			}
			requireJSON(t, answer, bankOutput)
		})
	}
}

func getWriteCalls() map[string]string {
	return map[string]string{
		"task_add":      `{"path":"Gone.md","text":"x"}`,
		"task_set_done": `{"path":"Gone.md","line":1,"done":true,"expectedText":"x"}`,
		"task_edit":     `{"path":"Gone.md","line":1,"text":"y","expectedText":"x"}`,
		"task_remove":   `{"path":"Gone.md","line":1,"expectedText":"x"}`,
	}
}

func TestAWriteToolReportsWhyTheTaskWasNotChanged(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{edit.ErrNoNote, "Gone.md is not a note of the vault"},
		{edit.ErrNotTask, "the line is not a task"},
		{edit.ErrNoExpected, "expectedText is required"},
		{edit.ErrChanged, "the task text is not the expected text"},
		{edit.ErrInvalidText, "one non-empty line"},
	} {
		for tool, arguments := range getWriteCalls() {
			t.Run(tool+" "+c.want, func(t *testing.T) {
				u := &useCases{err: c.err}
				if tool == "task_set_done" {
					u.err = complete.FindError{Err: c.err}
				}

				if _, failure := invoke(t, u, tool, arguments); !strings.Contains(failure, c.want) {
					t.Errorf("error = %q, want it to mention %q", failure, c.want)
				}
			})
		}
	}
}

func TestTaskTickOfAChangeTheNoteRefusesReturnsTheReason(t *testing.T) {
	for refusal, want := range map[complete.Refusal]string{
		complete.RefusalNotFound:          "no longer that task",
		complete.RefusalUnreadable:        "frontmatter cannot be read",
		complete.RefusalStale:             "changed while the task was written",
		complete.RefusalInvalidRecurrence: "recurrence that cannot be ticked",
		complete.RefusalNotOpen:           "the task is not open",
		complete.RefusalNotDone:           "the task is not done",
	} {
		t.Run(string(refusal), func(t *testing.T) {
			_, failure := invoke(t, &useCases{refusal: refusal}, "task_set_done", getWriteCalls()["task_set_done"])

			if !strings.Contains(failure, want) {
				t.Errorf("error = %q, want it to mention %q", failure, want)
			}
		})
	}
}

func TestTaskTickReturnsTheErrorOfTheHost(t *testing.T) {
	_, failure := invoke(t, &useCases{err: errors.New("disk full")}, "task_set_done", getWriteCalls()["task_set_done"])

	if !strings.Contains(failure, "disk full") {
		t.Errorf("error = %q, want the failure of the host", failure)
	}
}

func TestTheRegistryDeclaresTheFiveToolsWithTheirEffects(t *testing.T) {
	registry, err := tasktools.New(&useCases{}, today.New(fixedClock{})).BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	listed, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]tools.Effect{}
	for _, tool := range listed.Tools {
		got[tool.Name] = tool.Effect
	}

	want := map[string]tools.Effect{
		"task_list": tools.ReadOnly, "task_add": tools.ReadWrite, "task_set_done": tools.ReadWrite,
		"task_edit": tools.ReadWrite, "task_remove": tools.ReadWrite,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tools = %v, want %v", got, want)
	}
}

func TestTheTaskToolTextsFollowTheRules(t *testing.T) {
	registry, err := tasktools.New(&useCases{}, today.New(fixedClock{})).BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}

	toolstest.CheckTexts(t, registry)
}
