package windowlifecycle

import (
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// updatingIndex is the task ID for a file written to the vault that the index did not follow.
const updatingIndex = "update index"

// Writes tracks the operations the window waits for on close and reports failures to update the index.
type Writes struct {
	writing inflight
	window  *Window
}

// NewWrites returns the writes of a window that tells its tasks to window.
func NewWrites(window *Window) *Writes { return &Writes{window: window} }

// AdmitWrite tracks a data operation until its caller releases it.
func (w *Writes) AdmitWrite() (func(), error) {
	if !w.BeginWrite() {
		return nil, windowdomain.ErrClosing
	}
	return w.FinishWrite, nil
}

// BeginWrite registers a write and reports false once the window is closing, when nothing may be
// written.
func (w *Writes) BeginWrite() bool { return w.writing.begin() }

// FinishWrite ends a write that BeginWrite registered.
func (w *Writes) FinishWrite() { w.writing.finish() }

// Seal refuses new writes and answers with what closes once the writes taken have finished.
func (w *Writes) Seal() <-chan struct{} { return w.writing.seal() }

// Open accepts writes again.
func (w *Writes) Open() { w.writing.in.Open() }

// ReportIndex shows the task that tells the user the index did not follow a write when isOutdated, and takes it
// away after a write that succeeded. A write that failed leaves it as it is.
func (w *Writes) ReportIndex(isOutdated bool, err error) {
	switch {
	case isOutdated:
		w.window.AddTask(work.Task{ID: updatingIndex, Title: "Update index", Error: edit.ErrIndexOutdated.Error()})
	case err == nil:
		w.window.RemoveTask(updatingIndex)
	}
}
