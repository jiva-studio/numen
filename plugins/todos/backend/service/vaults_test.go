package service

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchfunction/searchfunctiontest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/todos/backend/testsupport"
	"github.com/jiva-studio/numen/plugins/todos/backend/testsupport/vaulttest"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/complete"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/edit"
	getday "github.com/jiva-studio/numen/plugins/todos/backend/usecase/today"
	"github.com/jiva-studio/numen/plugins/todos/backend/wire/queryfns"
	"github.com/jiva-studio/numen/plugins/todos/backend/wire/tasktools"
)

type testClock struct{}

func (testClock) Now() time.Time {
	return time.Date(2026, time.November, 14, 12, 0, 0, 0, time.UTC)
}

const noteOfA = "- [ ] in a due:2026-11-01\n"

// shownVault is vault a, which the window shows and the plugin keeps the index of.
type shownVault struct {
	notes  *vaulttest.Vault
	vaults *Vaults
}

func newShownVault(t *testing.T) *shownVault {
	t.Helper()
	notes := vaulttest.New(map[string]string{"n.md": noteOfA})
	tasks := testsupport.NewTasks(notes, notes, notes)
	if err := tasks.Scan(t.Context()); err != nil {
		t.Fatal(err)
	}
	lock := &sync.Mutex{}
	editor := edit.New(notes, notes, tasks.Scanner, lock)
	scope := tasktools.Scope{
		Tasks: tasks.Query, Editor: editor,
		Completer: complete.NewSetListedTaskDone(editor, complete.New(notes, notes, tasks.Scanner, lock), getday.New(testClock{})),
	}
	shown := func(context.Context) (domain.VaultID, error) { return "a", nil }
	return &shownVault{notes: notes, vaults: NewVaults(shown, tasks.Query, scope)}
}

func (w *shownVault) invoke(t *testing.T, vaultID, name string, args any) (string, bool) {
	t.Helper()
	registry, err := tasktools.New(w.vaults, getday.New(testClock{})).BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	res, err := registry.InvokeTool(t.Context(), tools.Call{Name: name, Arguments: raw, VaultID: vaultID})
	if err != nil {
		t.Fatal(err)
	}
	result := res.GetResult()
	if result.GetIsError() {
		return result.GetText(), true
	}
	return string(result.GetStructured()), false
}

func TestToolsListTheTasksOfTheShownVault(t *testing.T) {
	w := newShownVault(t)

	got, isError := w.invoke(t, "a", "task_list", map[string]any{})

	if isError || !strings.Contains(got, `"total":1`) || !strings.Contains(got, "in a") {
		t.Errorf("task_list of a = %s, want its task", got)
	}
}

func TestToolsRefuseACallWithNoVaultAndTouchNothing(t *testing.T) {
	calls := map[string]map[string]any{
		"task_list":     {},
		"task_add":      {"path": "n.md", "text": "new"},
		"task_set_done": {"path": "n.md", "line": 1, "done": true, "expectedText": "in a"},
		"task_edit":     {"path": "n.md", "line": 1, "text": "x", "expectedText": "in a"},
		"task_remove":   {"path": "n.md", "line": 1, "expectedText": "in a"},
	}
	for name, args := range calls {
		t.Run(name, func(t *testing.T) {
			w := newShownVault(t)

			text, isError := w.invoke(t, "", name, args)

			if !isError || !strings.Contains(text, "names no vault") {
				t.Errorf("%s = %q, want a refusal naming no vault", name, text)
			}
			if got, _ := w.notes.GetNote("n.md"); got != noteOfA {
				t.Errorf("note = %q, want it unchanged", got)
			}
		})
	}
}

func TestToolsRefuseAVaultThatIsNotShown(t *testing.T) {
	for _, vaultID := range []string{"b", "missing"} {
		t.Run(vaultID, func(t *testing.T) {
			w := newShownVault(t)

			text, isError := w.invoke(t, vaultID, "task_add", map[string]any{"path": "n.md", "text": "new"})

			if !isError || !strings.Contains(text, "does not show") {
				t.Errorf("task_add = %q, want a refusal of a vault that is not shown", text)
			}
			if got, _ := w.notes.GetNote("n.md"); got != noteOfA {
				t.Errorf("note = %q, want it unchanged", got)
			}
		})
	}
}

func newFunctionClient(t *testing.T, vaults *Vaults) *searchfunctiontest.Client {
	t.Helper()
	registry, err := queryfns.New(vaults, getday.New(testClock{}))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": "t"}, func(s *server.Server) error {
		registry.Mount(s)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return searchfunctiontest.NewClient(web.Client(), web.URL, "t")
}

func TestFunctionsAnswerForTheShownVault(t *testing.T) {
	w := newShownVault(t)
	client := newFunctionClient(t, w.vaults)
	call := searchfunctiontest.Call{Function: "hasTaskOverdue", VaultID: "a"}

	got, _, err := client.MatchDocuments(t.Context(), call, []string{"n.md"})

	if err != nil || !slices.Equal(got, []string{"n.md"}) {
		t.Errorf("overdue in a = %v, %v, want n.md", got, err)
	}
}

func TestFunctionsRefuseACallWithNoVaultOrAVaultThatIsNotShown(t *testing.T) {
	w := newShownVault(t)
	client := newFunctionClient(t, w.vaults)
	for vaultID, want := range map[string]string{"": "names no vault", "b": "does not show"} {
		call := searchfunctiontest.Call{Function: "hasOpenTask", VaultID: vaultID}

		_, _, matchErr := client.MatchDocuments(t.Context(), call, []string{"n.md"})
		_, findErr := client.FindDocuments(t.Context(), call, 10)

		for _, err := range []error{matchErr, findErr} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("vault %q: err = %v, want a refusal with %q", vaultID, err, want)
			}
		}
	}
}
