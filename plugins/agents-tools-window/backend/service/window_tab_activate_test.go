package service_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

func getGuideTabs() []host.OpenTab {
	return []host.OpenTab{
		{ID: "tab-1", Kind: "reader:reader-pdf", Path: guidePath, Title: "Bird Guide", Place: `{"page":4,"pageCount":120}`},
		{ID: "tab-2", Kind: "reader:reader-pdf", Path: guidePath, Title: "Bird Guide", Place: `{"page":88,"pageCount":120}`},
		{ID: "tab-3", Kind: "note", Path: notePath, Title: "Gray Heron"},
	}
}

// tabActivateOutput is the result of window_tab_activate.
type tabActivateOutput struct {
	Tab tabOutput `json:"tab"`
}

func TestWindowTabActivateActivatesTheTabWithTheID(t *testing.T) {
	w := newWindowTools(t)
	w.window.Tabs, w.window.ActiveID = getGuideTabs(), "tab-2"

	var out tabActivateOutput
	if failure := w.call(t, "window_tab_activate", `{"tabId":"tab-2"}`, nil, &out); failure != "" {
		t.Fatal(failure)
	}
	if out.Tab.TabID != "tab-2" || out.Tab.Kind != "reader:reader-pdf" || out.Tab.Path != guidePath || out.Tab.Title != "Bird Guide" || !out.Tab.IsActive {
		t.Errorf("returned %+v, want tab-2 of the guide, active", out.Tab)
	}
	requirePlace(t, "the returned tab", out.Tab.Place, `{"page":88,"pageCount":120}`)
	if activated := w.window.ActivatedIDs; !slices.Equal(activated, []string{"tab-2"}) {
		t.Errorf("the window activated %v, want [tab-2]", activated)
	}
}

func TestWindowTabActivateSchemaRequiresOnlyTheTabID(t *testing.T) {
	w := newWindowTools(t)
	schema := getToolSchema(t, w.registry, "window_tab_activate", false)
	requireKeys(t, "the input schema of window_tab_activate", getSchemaProperties(t, schema), []string{"tabId"}, []string{"path", "title"})
	required, isList := schema["required"].([]any)
	if !isList {
		t.Fatalf("the input schema has no list of required keys: %v", schema["required"])
	}
	if !slices.Contains(required, any("tabId")) {
		t.Errorf("the input schema requires %v, want tabId", schema["required"])
	}
}

func TestWindowTabActivateDescriptionNamesWindowTabList(t *testing.T) {
	w := newWindowTools(t)
	description := w.getToolInfo(t, "window_tab_activate").GetDescription()
	for _, want := range []string{"window_tab_list", "asked", "changes what the window shows"} {
		if !strings.Contains(description, want) {
			t.Errorf("the description of window_tab_activate does not contain %q: %s", want, description)
		}
	}
	for _, absent := range []string{"path", "title"} {
		if strings.Contains(description, absent) {
			t.Errorf("the description of window_tab_activate contains %q: %s", absent, description)
		}
	}
}

func TestWindowTabActivateReturnsIsActiveFromTheWindow(t *testing.T) {
	w := newWindowTools(t)
	w.window.Tabs, w.window.ActiveID = getGuideTabs(), "tab-1"

	var out tabActivateOutput
	if failure := w.call(t, "window_tab_activate", `{"tabId":"tab-2"}`, nil, &out); failure != "" {
		t.Fatal(failure)
	}
	if out.Tab.TabID != "tab-2" || out.Tab.IsActive {
		t.Errorf("returned %+v, want tab-2 with isActive false", out.Tab)
	}
}
