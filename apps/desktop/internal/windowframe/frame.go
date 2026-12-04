// Package windowframe is the application window around the editor: it titles the main window after the open tabs,
// shows the dialogs that choose a folder or a file, and opens a window of its own for a torn-off tab.
package windowframe

import (
	"context"
	"errors"
	"path"

	"github.com/jiva-studio/numen/apps/desktop/internal/filedialog"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// ErrNoWindow is returned for a torn-off tab while the frame has no window to open it from.
var ErrNoWindow = errors.New("the application has no window to open")

const appName = "numen"

// Frame is made before the editor opens and is given the windows by Connect, so it does nothing until then.
type Frame struct {
	window *application.WebviewWindow
	opened *editor.Installation
	dialog *filedialog.Dialog
	detach func(tab windowdomain.DetachedTab) error
}

// Connect gives f the main window, the opened editor and the function that opens a torn-off tab in a window.
func (f *Frame) Connect(window *application.WebviewWindow, opened *editor.Installation, detach func(tab windowdomain.DetachedTab) error) {
	*f = Frame{window: window, opened: opened, dialog: filedialog.New(window), detach: detach}
}

func (f *Frame) ShowOpenTabs(open windowdomain.OpenTabs) {
	if f.window != nil {
		f.window.SetTitle(GetTitle(f.opened.GetCurrentVault(), open))
	}
}

func (f *Frame) ChooseFolder(ctx context.Context, title, startingAt string) (string, bool, error) {
	if f.dialog == nil {
		return "", false, machine.ErrNoFolderDialog
	}
	return f.dialog.ChooseFolder(ctx, title, startingAt)
}

func (f *Frame) ChooseFile(ctx context.Context, title, startingAt string, accept []string) (string, bool, error) {
	if f.dialog == nil {
		return "", false, machine.ErrNoFolderDialog
	}
	return f.dialog.ChooseFile(ctx, title, startingAt, accept)
}

func (f *Frame) ChooseSaveFile(ctx context.Context, title, name string, accept []string) (string, bool, error) {
	if f.dialog == nil {
		return "", false, machine.ErrNoFolderDialog
	}
	return f.dialog.ChooseSaveFile(ctx, title, name, accept)
}

func (f *Frame) DetachTab(_ context.Context, tab windowdomain.DetachedTab) error {
	if f.detach == nil {
		return ErrNoWindow
	}
	return f.detach(tab)
}

// GetTitle is the title of a window: the file of the tab in front, else the vault.
func GetTitle(v domain.Vault, open windowdomain.OpenTabs) string {
	if front, target := open.GetActiveTab(); target && front.Path != "" {
		return "numen — " + path.Base(front.Path)
	}
	if v.Name == "" {
		return appName
	}
	return "numen — " + v.Name
}
