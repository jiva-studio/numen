package editor

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/note"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/windowlifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
)

func TestSuccessfulMeaningSearchRemovesTheWordsOnlyTask(t *testing.T) {
	t.Parallel()
	tasks := run.NewTasks()
	var handled error
	state := SearchTasks{Tasks: &windowlifecycle.Window{Tasks: tasks, HandleError: func(err error) { handled = err }}}

	unreachable := errors.New("dial tcp: network is unreachable")
	state.ReportWordsAlone(unreachable)
	if !errors.Is(handled, unreachable) {
		t.Errorf("handled %v, want the cause %v", handled, unreachable)
	}
	if !hasTask(tasks, work.WordsAlone) {
		t.Fatal("a failed search by meaning left no task")
	}
	state.ClearWordsAlone()
	if hasTask(tasks, work.WordsAlone) {
		t.Fatalf("the words-only task stayed after the source answered: %v", tasks.List())
	}
}

func hasTask(tasks *run.Tasks, id string) bool {
	for _, task := range tasks.List() {
		if task.ID == id {
			return true
		}
	}
	return false
}

type testWindow struct {
	*Session
	*PageAccess
	Events      *Events
	writeReport note.Writes
}

func newTestWindow(tasks *run.Tasks, frame Frame, emit func(string)) *testWindow {
	session := NewSession(frame)
	pages := NewPageAccess(tasks, session)
	return &testWindow{Session: session, PageAccess: pages, Events: &Events{Emit: emit}, writeReport: note.Writes{ReportIndex: pages.Writes.ReportIndex}}
}
