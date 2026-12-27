package window_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/usecase/window"
)

func getHeronTab() host.OpenTab {
	return host.OpenTab{ID: "tab-1", Kind: "note", Path: "notes/Heron.md", Title: "Gray Heron"}
}

func getGuideTab() host.OpenTab {
	return host.OpenTab{ID: "tab-2", Kind: "reader:reader-pdf", Path: "library/Bird Guide.pdf", Title: "Bird Guide", Place: `{"page":88}`}
}

func newWindow() *testsupport.Window {
	return &testsupport.Window{Tabs: []host.OpenTab{getHeronTab(), getGuideTab()}, ActiveID: "tab-1"}
}

func TestListTabsReturnsTheTabsOfTheWindowBeforeTheFocus(t *testing.T) {
	tabs, activeID, err := window.NewControl(newWindow()).ListTabs(t.Context(), "notes/Inferred.md")

	if want := []host.OpenTab{getHeronTab(), getGuideTab()}; err != nil || !slices.Equal(tabs, want) || activeID != "tab-1" {
		t.Errorf("ListTabs = %+v, %q, %v, want the tabs of the window and tab-1", tabs, activeID, err)
	}
}

func TestListTabsInfersATabFromTheFocusWhenNoneIsOpen(t *testing.T) {
	inferred := []host.OpenTab{{ID: "front-tab", Path: "notes/Inferred.md", Title: "Inferred"}}
	for name, port := range map[string]window.Port{
		"the host offers no window": nil,
		"no window is open":         &testsupport.Window{Err: host.ErrNoWindow},
		"the window has no tab":     &testsupport.Window{},
	} {
		t.Run(name, func(t *testing.T) {
			control := window.NewControl(port)

			tabs, activeID, err := control.ListTabs(t.Context(), "notes/Inferred.md")
			if err != nil || !slices.Equal(tabs, inferred) || activeID != "front-tab" {
				t.Errorf("ListTabs = %+v, %q, %v, want the focus as the active tab", tabs, activeID, err)
			}

			tabs, activeID, err = control.ListTabs(t.Context(), "")
			if err != nil || len(tabs) != 0 || activeID != "" {
				t.Errorf("ListTabs without a focus = %+v, %q, %v, want no tab", tabs, activeID, err)
			}
		})
	}
}

func TestActivateTabActivatesTheOpenTabOnce(t *testing.T) {
	port := newWindow()

	tab, activeID, err := window.NewControl(port).ActivateTab(t.Context(), "tab-2")

	// The window keeps another tab active, and the caller learns it.
	if err != nil || tab != getGuideTab() || activeID != "tab-1" {
		t.Errorf("ActivateTab = %+v, %q, %v, want tab-2 and the active tab-1", tab, activeID, err)
	}
	if !slices.Equal(port.ActivatedIDs, []string{"tab-2"}) || len(port.FocusedNotes)+len(port.FocusedFiles) != 0 {
		t.Errorf("the window received the activations %v and the focus calls %v %v", port.ActivatedIDs, port.FocusedNotes, port.FocusedFiles)
	}
}

func TestActivateTabAsksTheWindowForNoTabItDoesNotHave(t *testing.T) {
	for id, want := range map[string]string{"tab-9": `no open tab has id "tab-9"`, "": "tabId is required"} {
		port := newWindow()

		_, _, err := window.NewControl(port).ActivateTab(t.Context(), id)

		if err == nil || err.Error() != want {
			t.Errorf("ActivateTab(%q) returned the error %v, want %q", id, err, want)
		}
		if len(port.ActivatedIDs) != 0 {
			t.Errorf("the window activated %v", port.ActivatedIDs)
		}
	}
}

func TestActivateTabReportsWhyTheHostDidNotActivateIt(t *testing.T) {
	deadline := errors.New("deadline_exceeded: activate tab")
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"the tab was closed meanwhile":   {fmt.Errorf("activate: %w", host.ErrNotExist), `no open tab has id "tab-2"`},
		"the window did not show it":     {fmt.Errorf("%w: %w", host.ErrTabNotShown, deadline), `the window did not show tab "tab-2" within 2 s`},
		"any other error is passed on":   {errors.New("window bus failed"), "window bus failed"},
		"the window was closed meantime": {host.ErrNoWindow, host.ErrNoWindow.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			port := newWindow()
			port.ActivateErr = c.err

			_, _, err := window.NewControl(port).ActivateTab(t.Context(), "tab-2")

			if err == nil || err.Error() != c.want {
				t.Errorf("ActivateTab returned the error %v, want %q", err, c.want)
			}
		})
	}
}

func TestAHostWithoutAWindowMovesNothing(t *testing.T) {
	control := window.NewControl(nil)

	_, _, activateErr := control.ActivateTab(t.Context(), "tab-1")
	_, noteErr := control.FocusNote(t.Context(), "notes/Heron.md")
	_, fileErr := control.FocusFile(t.Context(), "library/Bird Guide.pdf", nil)

	for call, err := range map[string]error{"ActivateTab": activateErr, "FocusNote": noteErr, "FocusFile": fileErr} {
		if !errors.Is(err, host.ErrNoWindow) {
			t.Errorf("%s returned the error %v, want %v", call, err, host.ErrNoWindow)
		}
	}
}

func TestFocusFileCountsTheHighlightedPassages(t *testing.T) {
	spans := []host.ByteSpan{{Start: 1500, Length: 80}, {Start: 400, Length: 700}}
	// The window opens a note whole and highlights none of the passages given for it.
	for path, want := range map[string]int{"library/Bird Guide.pdf": 2, "notes/Heron.md": 0, "notes/Heron.MD": 0} {
		port := newWindow()

		count, err := window.NewControl(port).FocusFile(t.Context(), path, spans)

		if err != nil || count != want {
			t.Errorf("FocusFile(%q) = %d, %v, want %d", path, count, err, want)
		}
		if requests := []testsupport.FocusRequest{{Path: path, Spans: spans}}; !reflect.DeepEqual(port.FocusedFiles, requests) {
			t.Errorf("the window received %+v, want %+v", port.FocusedFiles, requests)
		}
	}
}
