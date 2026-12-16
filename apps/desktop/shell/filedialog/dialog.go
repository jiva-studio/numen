// Package filedialog shows the dialogs in which the user picks a folder or a file.
package filedialog

import (
	"context"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
)

// Dialog is the system folder dialog, opened by the toolkit that owns the
// window. It belongs to that window and opens over it.
//
// One dialog is open at a time. A dialog whose caller names no folder opens at the user's documents
// folder, or the home folder without one: given no folder, Windows opens the working directory, which
// is System32 for a packaged app.
type Dialog struct {
	window application.Window

	mu     sync.Mutex
	isOpen bool
}

// ChooseFolder returns the folder the user selected, and false when the user closed the dialog.
// The wait for user input is not bounded.
// It is called on a goroutine serving the page: the toolkit opens the dialog on the thread that owns the window and returns the result here, so the wait happens off that thread.
func (d *Dialog) ChooseFolder(_ context.Context, title, startingAt string) (string, bool, error) {
	// The dialog library terminates the process when the machine has no settings
	// schemas to read, which closes the window and discards unsaved state.
	if !hasSchemas() {
		return "", false, machine.ErrNoFolderDialog
	}
	if !d.tryAcquire() {
		return "", false, machine.ErrChoosing
	}
	defer d.release()

	if title == "" {
		title = "Choose a folder"
	}
	dialog := application.Get().Dialog.OpenFile().
		AttachToWindow(d.window).
		CanChooseDirectories(true).
		CanChooseFiles(false).
		SetTitle(title).
		SetDirectory(getStartingFolder(startingAt))

	selected, err := dialog.PromptForSingleSelection()
	if err != nil {
		return "", false, err
	}
	return selected, selected != "", nil
}

// New returns the dialog that opens over window.
func New(window application.Window) *Dialog {
	return &Dialog{window: window}
}

func (d *Dialog) tryAcquire() bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.isOpen {
		return false
	}
	d.isOpen = true
	return true
}

func (d *Dialog) release() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.isOpen = false
}

// ChooseFile returns the file the user selected, and false when the user closed
// the dialog. The dialog shows the files whose extension is one of accept, or
// every file when accept is empty.
func (d *Dialog) ChooseFile(_ context.Context, title, startingAt string, accept []string) (string, bool, error) {
	if !hasSchemas() {
		return "", false, machine.ErrNoFolderDialog
	}
	if !d.tryAcquire() {
		return "", false, machine.ErrChoosing
	}
	defer d.release()

	if title == "" {
		title = "Choose a file"
	}
	dialog := application.Get().Dialog.OpenFile().
		AttachToWindow(d.window).
		CanChooseDirectories(false).
		CanChooseFiles(true).
		SetTitle(title).
		SetDirectory(getStartingFolder(startingAt))
	if len(accept) > 0 {
		dialog.AddFilter(getFilter(accept))
	}

	selected, err := dialog.PromptForSingleSelection()
	if err != nil {
		return "", false, err
	}
	return selected, selected != "", nil
}

// ChooseSaveFile returns the file the user chose to save to, and false when the user closed the
// dialog. The dialog opens at the user's documents folder, proposes name there, and shows the files
// whose extension is one of accept.
func (d *Dialog) ChooseSaveFile(_ context.Context, title, name string, accept []string) (string, bool, error) {
	if !hasSchemas() {
		return "", false, machine.ErrNoFolderDialog
	}
	if !d.tryAcquire() {
		return "", false, machine.ErrChoosing
	}
	defer d.release()

	dialog := application.Get().Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:                title,
		Filename:             name,
		Directory:            getStartingFolder(""),
		CanCreateDirectories: true,
		Window:               d.window,
	})
	if len(accept) > 0 {
		dialog.AddFilter(getFilter(accept))
	}

	selected, err := dialog.PromptForSingleSelection()
	if err != nil {
		return "", false, err
	}
	return selected, selected != "", nil
}

func getFilter(accept []string) (string, string) {
	patterns := make([]string, 0, len(accept))
	for _, extension := range accept {
		patterns = append(patterns, "*"+extension)
	}
	return strings.Join(accept, ", "), strings.Join(patterns, ";")
}
