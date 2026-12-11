// Package windowframe is the application window around the editor: it titles the main window after the open tabs,
// shows the dialogs that choose a folder or a file, and opens a window of its own for a torn-off tab.
package windowframe

import (
	"context"
	"errors"
	"path"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/apps/desktop/internal/filedialog"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// ErrNoWindow is returned for a torn-off tab while the frame has no window to open it from.
var ErrNoWindow = errors.New("the application has no window to open")

const appName = "numen"

// Frame is made before the editor opens and is given the windows by Connect, so it does nothing until then.
// When the window it titles closes, it moves to a window still open.
type Frame struct {
	mu      sync.Mutex
	windows []*application.WebviewWindow
	window  *application.WebviewWindow
	opened  *editor.Installation
	dialog  *filedialog.Dialog
	detach  func(tab windowdomain.DetachedTab) error
}

// Connect gives f the main window, the opened editor and the function that opens a torn-off tab in a window.
// It tracks the main window, so call it after the hooks that may cancel the close of that window.
func (f *Frame) Connect(window *application.WebviewWindow, opened *editor.Installation, detach func(tab windowdomain.DetachedTab) error) {
	f.mu.Lock()
	f.windows, f.window, f.opened, f.dialog, f.detach = nil, window, opened, filedialog.New(window), detach
	f.mu.Unlock()
	f.TrackWindow(window)
}

// GetWindow returns the window f titles and the dialog that opens over it.
func (f *Frame) GetWindow() (*application.WebviewWindow, *filedialog.Dialog) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.window, f.dialog
}

// TrackWindow adds window to the windows f moves to when the window it titles closes. Call it after the hooks that
// may cancel the close of window.
func (f *Frame) TrackWindow(window *application.WebviewWindow) {
	f.mu.Lock()
	f.windows = append(f.windows, window)
	f.mu.Unlock()
	// A hook and not a listener: a listener runs on its own goroutine after the window is destroyed, and a title or
	// dialog requested meanwhile would be sent to the destroyed window. A hook runs after the hooks registered
	// before it, so a close they cancel keeps the frame on this window.
	window.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		f.removeWindow(window)
	})
}

func (f *Frame) removeWindow(closing *application.WebviewWindow) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.windows = slices.DeleteFunc(f.windows, func(one *application.WebviewWindow) bool { return one == closing })
	if len(f.windows) == 0 {
		f.window, f.dialog = nil, nil
		return
	}
	if f.window != closing {
		return
	}
	open := f.windows[len(f.windows)-1]
	f.window, f.dialog = open, filedialog.New(open)
}

func (f *Frame) ShowOpenTabs(open windowdomain.OpenTabs) {
	f.mu.Lock()
	window, opened := f.window, f.opened
	f.mu.Unlock()
	if window != nil && opened != nil {
		window.SetTitle(GetTitle(opened.GetCurrentVault(), open))
	}
}

func (f *Frame) ChooseFolder(ctx context.Context, title, startingAt string) (string, bool, error) {
	_, dialog := f.GetWindow()
	if dialog == nil {
		return "", false, machine.ErrNoFolderDialog
	}
	return dialog.ChooseFolder(ctx, title, startingAt)
}

func (f *Frame) ChooseFile(ctx context.Context, title, startingAt string, accept []string) (string, bool, error) {
	_, dialog := f.GetWindow()
	if dialog == nil {
		return "", false, machine.ErrNoFolderDialog
	}
	return dialog.ChooseFile(ctx, title, startingAt, accept)
}

func (f *Frame) ChooseSaveFile(ctx context.Context, title, name string, accept []string) (string, bool, error) {
	_, dialog := f.GetWindow()
	if dialog == nil {
		return "", false, machine.ErrNoFolderDialog
	}
	return dialog.ChooseSaveFile(ctx, title, name, accept)
}

func (f *Frame) DetachTab(_ context.Context, tab windowdomain.DetachedTab) error {
	f.mu.Lock()
	detach := f.detach
	f.mu.Unlock()
	if detach == nil {
		return ErrNoWindow
	}
	return detach(tab)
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
