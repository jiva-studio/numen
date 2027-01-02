package todo

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func readHelpExample(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../help/tasks.md")
	if err != nil {
		t.Fatalf("read help: %v", err)
	}
	_, after, isFound := strings.Cut(string(raw), "```markdown\n")
	example, _, isClosed := strings.Cut(after, "```")
	if !isFound || !isClosed {
		t.Fatal("the help has no example")
	}
	return []byte(example)
}

func TestTheExampleOfTheHelpOfTasks(t *testing.T) {
	tasks := parse(t, readHelpExample(t))
	if len(tasks) != 4 {
		t.Fatalf("tasks = %d, want 4", len(tasks))
	}
	for _, task := range tasks {
		if len(task.Issues) != 0 {
			t.Errorf("%q has issues %v", task.Raw, task.Issues)
		}
	}
	if tasks[1].Priority != "A" || tasks[1].Due != "2026-12-01" {
		t.Errorf("priority and due date = %q %q", tasks[1].Priority, tasks[1].Due)
	}
	if len(tasks[2].Projects) != 1 || len(tasks[2].Contexts) != 1 || !strings.Contains(tasks[2].Text, "#speaking") {
		t.Errorf("project, context and tag of %+v", tasks[2])
	}
	if tasks[3].Status != StatusDone || tasks[3].DoneOn != "2026-11-20" {
		t.Errorf("done task = %+v", tasks[3])
	}
}

func TestTheLimitsOfTheHelpOfTasks(t *testing.T) {
	for _, text := range []string{"- [ ] \n", "```\n- [ ] in code\n```\n", "<!-- - [ ] in a comment -->\n", "-[ ] no space\n"} {
		if tasks := parse(t, []byte(text)); len(tasks) != 0 {
			t.Errorf("%q has tasks %+v", text, tasks)
		}
	}
	if task := parse(t, []byte("- [ ] Call due:tomorrow\n"))[0]; task.Due != "" {
		t.Errorf("due = %q, want none", task.Due)
	}
	_, _, err := ChangeLine("- [ ] Water the plants rec:1w", true, "2026-11-20")
	if !errors.Is(err, ErrInvalidRecurrence) {
		t.Errorf("ticking a recurring task: %v", err)
	}
}
