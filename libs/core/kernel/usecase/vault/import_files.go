package vault

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/port/windowport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// importingFiles is what a drop is called in the list of what is being done.
const importingFiles = "import-files"

// WriteGate admits the writes a window waits for before it closes.
type WriteGate interface {
	// BeginWrite registers a write and reports false once the window is closing, when nothing may be written.
	BeginWrite() bool
	// FinishWrite ends a write that BeginWrite registered.
	FinishWrite()
}

// Changes tells the views drawing the vault what changed.
type Changes interface {
	Publish(change window.Change)
}

// ImportFiles copies files dropped onto the window into a folder of the vault, shows the import as work
// while it runs, and tells the views what arrived.
type ImportFiles struct {
	imports Import
	gate    WriteGate
	tasks   windowport.Tasks
	changes Changes
}

// NewImportFiles returns the use case over the import of files, the writes the window waits for, the list
// of work and the feed of changes.
func NewImportFiles(imports Import, gate WriteGate, tasks windowport.Tasks, changes Changes) ImportFiles {
	return ImportFiles{imports: imports, gate: gate, tasks: tasks, changes: changes}
}

// Execute copies the paths into the folder into of the vault, the root being the empty path. It runs where
// the drop reached the application and returns the paths that landed in the folder. The task keeps the failures
// it names. A window showing no vault, a drop of no
// path and a window that is closing import nothing.
// The watcher does not report images or archives, so the change names what arrived itself.
func (u ImportFiles) Execute(ctx context.Context, v domain.Vault, into string, paths []string) []string {
	return u.execute(ctx, v, into, paths, false)
}

// ExecuteWithUniqueNames numbers conflicting file names in the destination folder.
func (u ImportFiles) ExecuteWithUniqueNames(ctx context.Context, v domain.Vault, into string, paths []string) []string {
	return u.execute(ctx, v, into, paths, true)
}

func (u ImportFiles) execute(ctx context.Context, v domain.Vault, into string, paths []string, useUniqueNames bool) []string {
	if len(paths) == 0 || v.ID == "" || !u.gate.BeginWrite() {
		return nil
	}
	defer u.gate.FinishWrite()

	task := work.Task{ID: importingFiles + " " + into, Title: "task.importFiles", About: into}
	u.tasks.AddTask(task)

	imported, err := u.imports.execute(ctx, v, into, paths, useUniqueNames)
	direct := imported.ListDirectChildren(into)
	if len(direct) > 0 {
		u.changes.Publish(window.Change{Paths: direct})
	}
	if err != nil {
		task.Error, task.Cause = "task.importFiles.failed", err
		u.tasks.AddTask(task)
		return direct
	}
	if text, params := imported.DescribeFailures(); text != "" {
		task.Error, task.Params, task.Cause = text, params, imported.JoinFailures()
		u.tasks.AddTask(task)
		return direct
	}
	u.tasks.RemoveTask(task.ID)
	return direct
}
