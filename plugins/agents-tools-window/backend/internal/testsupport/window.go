// Package testsupport holds the stubs of the host the tests of the plugin are built with.
package testsupport

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// FocusRequest is one FocusFile call a Window received.
type FocusRequest struct {
	Path  string
	Spans []host.ByteSpan
}

// Window returns the values it is given and records the calls that move it. Err ends every call and ActivateErr
// the activation of a tab. Like every call to the host, a call with a canceled context returns the error of the
// context.
type Window struct {
	Tabs         []host.OpenTab
	ActiveID     string
	Note         host.FocusedNote
	Err          error
	ActivateErr  error
	FocusedNotes []string
	FocusedFiles []FocusRequest
	ActivatedIDs []string
}

// ReadOpenTabs returns Tabs and ActiveID.
func (w *Window) ReadOpenTabs(ctx context.Context) ([]host.OpenTab, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if w.Err != nil {
		return nil, "", w.Err
	}
	return w.Tabs, w.ActiveID, nil
}

// ActivateTab records the id and returns the tab with it and ActiveID, which stays as it is.
func (w *Window) ActivateTab(ctx context.Context, id string) (host.OpenTab, string, error) {
	if err := ctx.Err(); err != nil {
		return host.OpenTab{}, "", err
	}
	w.ActivatedIDs = append(w.ActivatedIDs, id)
	if w.ActivateErr != nil {
		return host.OpenTab{}, "", w.ActivateErr
	}
	var found host.OpenTab
	for _, tab := range w.Tabs {
		if tab.ID == id {
			found = tab
		}
	}
	return found, w.ActiveID, w.Err
}

// FocusNote records the path and returns Note.
func (w *Window) FocusNote(ctx context.Context, path string) (host.FocusedNote, error) {
	if err := ctx.Err(); err != nil {
		return host.FocusedNote{}, err
	}
	w.FocusedNotes = append(w.FocusedNotes, path)
	return w.Note, w.Err
}

// FocusFile records the call.
func (w *Window) FocusFile(ctx context.Context, path string, spans []host.ByteSpan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w.FocusedFiles = append(w.FocusedFiles, FocusRequest{Path: path, Spans: spans})
	return w.Err
}
