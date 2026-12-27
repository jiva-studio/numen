package plugins

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	todosPlugin = "todos"
	today       = "2026-05-04"
)

type task struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Raw    string `json:"raw"`
	Text   string `json:"text"`
	Status string `json:"status"`
}

func TestTickingATaskChangesTheFile(t *testing.T) {
	c := startCore(t, map[string]string{"Beds.md": "# May\n\n- [ ] Sow the beans\n- [ ] Water the peas\n"}, map[string]map[string]any{todosPlugin: nil})
	tasks := c.waitForTasks(t, "Sow the beans", "Water the peas")

	var ticked struct {
		Error string `json:"error"`
	}
	request := map[string]any{"path": tasks[0].Path, "line": tasks[0].Line, "raw": tasks[0].Raw, "isDone": true, "today": today}
	if err := c.call(t.Context(), "md.numen.todos/SetTaskDone", request, &ticked); err != nil || ticked.Error != "" {
		t.Fatalf("SetTaskDone returned the error %q: %v", ticked.Error, err)
	}

	want := "# May\n\n- [x] Sow the beans done:" + today + "\n- [ ] Water the peas\n"
	if got := readNote(t, c, "Beds.md"); got != want {
		t.Errorf("the file holds %q, want %q", got, want)
	}
}

func TestNoteEditedOutsideChangesTheListOfTasks(t *testing.T) {
	c := startCore(t, map[string]string{"Beds.md": "- [ ] Sow the beans\n"}, map[string]map[string]any{todosPlugin: nil})
	c.waitForTasks(t, "Sow the beans")

	c.writeFile(t, "Beds.md", "- [ ] Sow the beans\n- [ ] Stake the beans\n")
	// The window sends the path of a changed note.
	if err := c.call(t.Context(), "md.numen.todos/RefreshIndex", map[string]any{"paths": []string{"Beds.md"}}, &struct{}{}); err != nil {
		t.Fatal(err)
	}

	c.waitForTasks(t, "Sow the beans", "Stake the beans")
}

func (c *core) waitForTasks(t *testing.T, texts ...string) []task {
	t.Helper()
	return waitUntil(t, "the tasks "+strings.Join(texts, ", "), func(ctx context.Context) ([]task, bool, error) {
		var list struct {
			Tasks []task `json:"tasks"`
		}
		err := c.call(ctx, "md.numen.todos/ListTasks", map[string]any{"today": today}, &list)
		return list.Tasks, slices.EqualFunc(list.Tasks, texts, func(one task, text string) bool { return one.Text == text }), err
	})
}

func (c *core) writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(c.vault, path), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
