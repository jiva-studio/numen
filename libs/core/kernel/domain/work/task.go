// Package work is the unit of work the core shows the user while it runs.
package work

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// What each pass behind a window is called in the list of what is being done. One name each, so a
// pass that reports itself again replaces itself.
const (
	WalkingNotes  = "walking-the-notes"
	IndexingTexts = "indexing-the-file-texts"
	MakingVectors = "making-the-vectors"
	// WordsAlone is the task ID for a search that runs without semantic retrieval.
	WordsAlone = "search-by-words-only"
)

// A Task is one unit of work as presented to the user. Error is the key of the sentence that says why it failed, and
// Cause is the technical error behind it, which goes to the log.
type Task struct {
	ID          string
	TextSubject TextSubject

	Title string
	About string

	Count, Total int64

	Error string
	Cause error

	Params map[string]string

	IsUserStarted bool

	Kind Kind

	Unit Unit

	PluginID, PluginName string

	Cancel context.CancelFunc
}

// TextSubject identifies the text a task produces. Its zero value describes work without a text.
type TextSubject struct {
	VaultID domain.VaultID
	Path    string
	Kind    domain.TextKind
}

// IsComplete reports whether the subject specifies one text.
func (s TextSubject) IsComplete() bool {
	return s.VaultID != "" && s.Path != "" && s.Kind != ""
}

// SelectTasks returns the work for this subject. The zero value selects every task.
func (s TextSubject) SelectTasks(tasks []Task) []Task {
	if s == (TextSubject{}) {
		return tasks
	}
	var selected []Task
	for _, task := range tasks {
		if task.TextSubject == s {
			selected = append(selected, task)
		}
	}
	return selected
}

// Kind is what an entry of the list of tasks is.
type Kind int

const (
	// KindWork is a piece of work that runs, stops, or fails.
	KindWork Kind = iota
	// KindNotice is a message of the core. It is neither running nor failed.
	KindNotice
)

// Unit is what a piece of work counts. Bytes are read out in the sizes a
// person reads them in, and everything else is counted one by one.
type Unit int

const (
	Things Unit = iota
	Bytes
	// Seconds are a stretch of a recording, read out as a length of time.
	Seconds
)
