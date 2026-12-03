package complete

import (
	"context"

	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
)

// Finder returns the task at a line of a note when its text is the expected text.
type Finder interface {
	Find(ctx context.Context, path string, line int, expected string) (todo.Task, error)
}

// Day names the day a tick is made on.
type Day interface {
	Execute() string
}

// FindError is the failure to find the listed task: the note, the line or the text no longer match.
type FindError struct {
	Err error
}

// Error returns the reason the task was not found.
func (e FindError) Error() string { return e.Err.Error() }

// Unwrap returns the reason the task was not found.
func (e FindError) Unwrap() error { return e.Err }

// ListedRequest names a task as a listing of the tasks gave it: its note, its line and its text.
type ListedRequest struct {
	Path         string
	Line         int
	ExpectedText string
	IsDone       bool
}

// SetListedTaskDone ticks or unticks the task a listing gave, on the day of the clock, when the line
// still has the text the listing showed.
type SetListedTaskDone struct {
	find  Finder
	set   *SetTaskDone
	today Day
}

// NewSetListedTaskDone returns the use case over the finder, the tick and the day.
func NewSetListedTaskDone(find Finder, set *SetTaskDone, today Day) *SetListedTaskDone {
	return &SetListedTaskDone{find: find, set: set, today: today}
}

// Execute finds the task and changes it. A task that is not found is a FindError, and a change the
// note does not allow is the Refusal of the result. The task of the result has the path of the request.
func (u *SetListedTaskDone) Execute(ctx context.Context, req ListedRequest) (Result, error) {
	found, err := u.find.Find(ctx, req.Path, req.Line, req.ExpectedText)
	if err != nil {
		return Result{}, FindError{Err: err}
	}
	result, err := u.set.Execute(ctx, Request{
		Path: req.Path, Line: req.Line, IsProseLine: false, Raw: found.Raw, IsDone: req.IsDone, Today: u.today.Execute(),
	})
	if err != nil || result.Refusal != "" {
		return result, err
	}
	result.Task.Path = req.Path
	return result, nil
}
