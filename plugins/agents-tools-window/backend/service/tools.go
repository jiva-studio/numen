package service

import (
	"context"
	"encoding/json"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/readerplace"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/usecase/editpreview"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/usecase/window"
)

// Host provides the files of the vaults and the window to the window tools. Files returns the reader of
// the vault with the identity, and the empty identity is the vault the window shows. A nil field means
// the host offers none.
type Host struct {
	GetFiles func(vault domain.VaultID) host.FileReader
	Window   host.Window
}

// RegisterTools registers all window interaction and edit preview tools on the given registry. The tab
// list gives a tab no place when its reader reported none or reported a place in another shape.
func RegisterTools(registry *tools.Registry, on Host) error {
	control := window.NewControl(on.Window)
	creator := editpreview.NewCreator(newPreviewFiles(on.GetFiles))
	for _, add := range []func(*tools.Registry) error{
		func(r *tools.Registry) error { return addWindowTabList(r, control) },
		func(r *tools.Registry) error { return addWindowTabActivate(r, control) },
		func(r *tools.Registry) error { return addNoteFocus(r, control) },
		func(r *tools.Registry) error { return addSourceFocus(r, control) },
		func(r *tools.Registry) error { return addNoteEditPreview(r, creator) },
	} {
		if err := add(registry); err != nil {
			return err
		}
	}
	return nil
}

func addWindowTabList(registry *tools.Registry, control window.Control) error {
	return tools.Add(registry, tools.Spec{
		Name:  "window_tab_list",
		Title: "List open window tabs",
		Description: "List the open tabs of the window with their titles, paths, kinds and places, " +
			"and the identifier of the active tab. The place is the one the reader of the tab reported, " +
			"omitted for a tab with none. Call it before describing the active tab.",
		Effect:       tools.ReadOnly,
		Instructions: []string{tabListSentence},
		Requires:     []string{host.PermissionWindowFocus},
	}, func(ctx context.Context, _ api.WindowTabListInput) (api.WindowTabListOutput, error) {
		open, activeID, err := control.ListTabs(ctx, tools.GetCallContext(ctx)["focus"])
		if err != nil {
			return api.WindowTabListOutput{}, err
		}
		return api.WindowTabListOutput{Tabs: newTabInfos(open, activeID), ActiveTabID: activeID}, nil
	})
}

func addNoteEditPreview(registry *tools.Registry, creator editpreview.Creator) error {
	return tools.Add(registry, tools.Spec{
		Name:  "note_edit_preview",
		Title: "Preview note edit",
		Description: "Build a unified diff of a proposed change to a note, with the numbers of added and " +
			"removed lines, without writing the note. Nothing is shown in the editor: include the diff " +
			"in the answer to show the change.",
		Effect: tools.ReadOnly,
	}, func(ctx context.Context, in api.NoteEditPreviewInput) (api.NoteEditPreviewOutput, error) {
		created, err := creator.Create(ctx, editpreview.Request{
			Vault:        domain.VaultID(tools.GetVault(ctx)),
			Path:         in.Path,
			ProposedText: in.ProposedText,
			OriginalText: in.OriginalText,
			Diff:         in.Diff,
		})
		if err != nil {
			return api.NoteEditPreviewOutput{}, err
		}
		return api.NoteEditPreviewOutput{
			Path:      created.Path,
			Diff:      created.Diff,
			Additions: created.Additions,
			Deletions: created.Deletions,
		}, nil
	})
}

func newTabInfos(open []host.OpenTab, activeID string) []api.TabInfo {
	tabs := make([]api.TabInfo, 0, len(open))
	for _, tab := range open {
		tabs = append(tabs, newTabInfo(tab, activeID))
	}
	return tabs
}

func newTabInfo(tab host.OpenTab, activeID string) api.TabInfo {
	return api.TabInfo{
		TabID:    tab.ID,
		Kind:     tab.Kind,
		Path:     tab.Path,
		Title:    tab.Title,
		Place:    newPlace(tab.Place),
		IsActive: tab.ID != "" && tab.ID == activeID,
	}
}

func newPlace(reported string) *api.Place {
	var place readerplace.Place
	if reported == "" || json.Unmarshal([]byte(reported), &place) != nil || place == (readerplace.Place{}) {
		return nil
	}
	return &api.Place{
		Page:            place.Page,
		PageCount:       place.PageCount,
		PositionSeconds: place.PositionSeconds,
		CFI:             place.CFI,
		Chapter:         place.Chapter,
	}
}

func newPreviewFiles(files func(vault domain.VaultID) host.FileReader) editpreview.Files {
	if files == nil {
		return nil
	}
	return func(vault domain.VaultID) editpreview.Vault {
		reader := files(vault)
		if reader == nil {
			return nil
		}
		return reader
	}
}
