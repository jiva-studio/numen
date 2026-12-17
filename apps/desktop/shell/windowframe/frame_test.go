package windowframe

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/apps/desktop/shell/filedialog"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestFrame_UnconnectedAndDetach(t *testing.T) {
	f := &Frame{}
	f.ShowOpenTabs(windowdomain.OpenTabs{})

	if _, ok, err := f.ChooseFolder(t.Context(), "Pick", ""); ok || !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseFolder() = (%v, %v), want (false, ErrNoFolderDialog)", ok, err)
	}
	if _, ok, err := f.ChooseFile(t.Context(), "Pick", "", nil); ok || !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseFile() = (%v, %v), want (false, ErrNoFolderDialog)", ok, err)
	}
	if _, ok, err := f.ChooseSaveFile(t.Context(), "Save", "note.md", nil); ok || !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseSaveFile() = (%v, %v), want (false, ErrNoFolderDialog)", ok, err)
	}
	if err := f.DetachTab(t.Context(), windowdomain.DetachedTab{ID: "t1"}); !errors.Is(err, ErrNoWindow) {
		t.Errorf("DetachTab() without handler = %v, want ErrNoWindow", err)
	}

	var detached windowdomain.DetachedTab
	f.detach = func(tab windowdomain.DetachedTab) error {
		detached = tab
		return nil
	}
	want := windowdomain.DetachedTab{ID: "t2"}
	if err := f.DetachTab(t.Context(), want); err != nil {
		t.Errorf("DetachTab() with handler = %v, want nil", err)
	}
	if detached.ID != want.ID {
		t.Errorf("detached tab ID = %q, want %q", detached.ID, want.ID)
	}
}

func TestFrame_RemoveLastWindowClearsWindowAndDialog(t *testing.T) {
	first := &application.WebviewWindow{}
	second := &application.WebviewWindow{}
	f := &Frame{
		windows: []*application.WebviewWindow{first, second},
		window:  first,
		dialog:  filedialog.New(first),
	}

	f.removeWindow(first)
	gotWindow, gotDialog := f.GetWindow()
	if gotWindow != second {
		t.Fatalf("GetWindow() window = %v, want second window", gotWindow)
	}
	if gotDialog == nil {
		t.Fatal("GetWindow() dialog = nil, want dialog for remaining window")
	}

	f.removeWindow(second)
	gotWindow, gotDialog = f.GetWindow()
	if gotWindow != nil || gotDialog != nil {
		t.Fatalf("GetWindow() after last window closed = (%v, %v), want (nil, nil)", gotWindow, gotDialog)
	}
}

// TestTheWindowIsNamedAfterTheFileInFrontOfThePerson checks that the page
// reports which tab it is showing, and the window is named after the file of
// that tab.
func TestTheWindowIsNamedAfterTheFileInFrontOfThePerson(t *testing.T) {
	vault := domain.Vault{ID: "one", Name: "Notes"}
	for name, c := range map[string]struct {
		vault domain.Vault
		open  windowdomain.OpenTabs
		want  string
	}{
		"a note in front": {
			vault: vault,
			open: windowdomain.OpenTabs{
				ActiveID: "two",
				Tabs: []windowdomain.Tab{
					{ID: "one", Kind: "plex", Path: "Entropy.md"},
					{ID: "two", Kind: "note", Path: "Reading/Order.md"},
				},
			},
			want: "numen — Order.md",
		},
		"a tab holding no file": {
			vault: vault,
			open: windowdomain.OpenTabs{
				ActiveID: "one",
				Tabs:     []windowdomain.Tab{{ID: "one", Kind: "settings"}},
			},
			want: "numen — Notes",
		},
		"a window with nothing open": {vault: vault, want: "numen — Notes"},
		"a window standing on no vault": {
			open: windowdomain.OpenTabs{ActiveID: "one", Tabs: []windowdomain.Tab{{ID: "one", Kind: "files"}}},
			want: "numen",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := GetTitle(c.vault, c.open); got != c.want {
				t.Errorf("the window is called %q", got)
			}
		})
	}
}

// Closing a window other than the one the frame titles keeps the frame on it.
func TestFrame_ClosingAnotherWindowKeepsTheFrontWindow(t *testing.T) {
	front, behind, last := &application.WebviewWindow{}, &application.WebviewWindow{}, &application.WebviewWindow{}
	dialog := filedialog.New(front)
	f := &Frame{windows: []*application.WebviewWindow{front, behind, last}, window: front, dialog: dialog}

	f.removeWindow(behind)

	if gotWindow, gotDialog := f.GetWindow(); gotWindow != front || gotDialog != dialog {
		t.Errorf("GetWindow() = (%p, %p), want the front window and its dialog (%p, %p)", gotWindow, gotDialog, front, dialog)
	}
}

// A frame that has lost its window, or has a window and no editor yet, titles nothing and asks the editor nothing.
func TestFrame_ShowOpenTabsWithoutAWindowOrAnEditorTitlesNothing(t *testing.T) {
	open := windowdomain.OpenTabs{ActiveID: "a", Tabs: []windowdomain.Tab{{ID: "a", Kind: "note", Path: "Alpha.md"}}}
	for name, f := range map[string]*Frame{
		"no window": {opened: &editor.Installation{}},
		"no editor": {window: &application.WebviewWindow{}},
		"neither":   {},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if fault := recover(); fault != nil {
					t.Errorf("ShowOpenTabs reached for what the frame does not have: %v", fault)
				}
			}()
			f.ShowOpenTabs(open)
		})
	}
}
