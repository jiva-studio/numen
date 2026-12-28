package editor

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
)

// SearchTasks reports the availability of search on the window's task list.
type SearchTasks struct{ Tasks searchTaskList }

type searchTaskList interface {
	AddTask(work.Task)
	RemoveTask(string)
}

// ReportWordsAlone records that the search runs on words only, with the reason. It is a task because
// a window opened from a desktop entry has no terminal.
func (s SearchTasks) ReportWordsAlone(err error) {
	s.Tasks.AddTask(work.Task{ID: work.WordsAlone, Title: "task.wordsOnly", Error: "task.wordsOnly.failed", Cause: err})
}

// ClearWordsAlone removes the words-only task once a search source answers again.
func (s SearchTasks) ClearWordsAlone() {
	s.Tasks.RemoveTask(work.WordsAlone)
}

// ReportFloorError records a similarity floor that is stored and cannot be read.
func (s SearchTasks) ReportFloorError(err error) {
	s.Tasks.AddTask(work.Task{ID: readingTheFloor, Title: "task.readSearchFloor", Error: "task.readSearchFloor.failed", Cause: err})
}

// ReportSettingsError records a settings file whose search settings cannot be read.
func (s SearchTasks) ReportSettingsError(err error) {
	s.Tasks.AddTask(work.Task{ID: readingTheSettings, Title: "task.readSettings", Error: "task.readSettings.failed", Cause: err})
}
