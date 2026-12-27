package service

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/api"
)

func TestRegisterTools(t *testing.T) {
	registry := tools.New()
	if err := RegisterTools(registry, Host{}); err != nil {
		t.Fatalf("RegisterTools: %v", err)
	}

	listed, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}

	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		names = append(names, tool.GetName())
	}

	slices.Sort(names)
	if want := []string{"note_edit_preview", "note_focus", "source_focus", "window_tab_activate", "window_tab_list"}; !slices.Equal(names, want) {
		t.Errorf("ListTools returns %v, want %v", names, want)
	}

	// Registering duplicate tools returns an error.
	if err := RegisterTools(registry, Host{}); err == nil {
		t.Errorf("expected error when registering duplicate tools")
	}
	if err := mount(server.New(), registry, Host{}); err == nil {
		t.Errorf("expected error when mounting duplicate tools")
	}
}

func TestConnectHostReturnsClientsOnlyWithoutError(t *testing.T) {
	endpoint := hostcall.Endpoint{BaseURL: "http://127.0.0.1:1", Token: "window-token"}
	if on := connectHost(endpoint, errors.New("no host")); on.GetFiles != nil || on.Window != nil {
		t.Errorf("connectHost with error = %+v, want zero Host", on)
	}
	on := connectHost(endpoint, nil)
	if on.GetFiles == nil || on.Window == nil || on.GetFiles("vault") == nil {
		t.Errorf("connectHost without error = %+v, want Files and Window", on)
	}
}

func TestWindowTabListReturnsNoTabsForAnEmptyWindow(t *testing.T) {
	registry := tools.New()
	if err := RegisterTools(registry, Host{}); err != nil {
		t.Fatalf("RegisterTools: %v", err)
	}

	resp, err := registry.InvokeTool(t.Context(), tools.Call{
		Name:      "window_tab_list",
		Arguments: []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	result := resp.GetResult()
	if result.GetIsError() {
		t.Fatalf("unexpected refusal: %s", result.GetText())
	}

	var output api.WindowTabListOutput
	if err := json.Unmarshal(result.GetStructured(), &output); err != nil {
		t.Fatalf("unmarshal output: %v", err)
	}
	if len(output.Tabs) != 0 {
		t.Errorf("len(Tabs) = %d, want 0", len(output.Tabs))
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(result.GetStructured(), &keys); err != nil {
		t.Fatalf("unmarshal output: %v", err)
	}
	if _, hasSummary := keys["summary"]; hasSummary {
		t.Errorf("the result has a summary: %s", result.GetStructured())
	}
}

func TestWindowTabListUsesTheFocusOfTheCall(t *testing.T) {
	registry := tools.New()
	if err := RegisterTools(registry, Host{}); err != nil {
		t.Fatalf("RegisterTools: %v", err)
	}

	resp, err := registry.InvokeTool(t.Context(), tools.Call{
		Name:      "window_tab_list",
		Arguments: []byte(`{}`),
		Context:   map[string]string{"focus": "notes/inferred.md"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	var output api.WindowTabListOutput
	if err := json.Unmarshal(resp.GetResult().GetStructured(), &output); err != nil {
		t.Fatalf("unmarshal output: %v", err)
	}
	if len(output.Tabs) != 1 {
		t.Fatalf("len(Tabs) = %d, want 1", len(output.Tabs))
	}
	if output.Tabs[0].Path != "notes/inferred.md" {
		t.Errorf("Tabs[0].Path = %q, want notes/inferred.md", output.Tabs[0].Path)
	}
	var keys struct {
		ActiveTabID string `json:"activeTabId"`
		Tabs        []struct {
			TabID string `json:"tabId"`
		} `json:"tabs"`
	}
	if err := json.Unmarshal(resp.GetResult().GetStructured(), &keys); err != nil {
		t.Fatalf("unmarshal output: %v", err)
	}
	if keys.ActiveTabID != "front-tab" || len(keys.Tabs) != 1 || keys.Tabs[0].TabID != "front-tab" {
		t.Errorf("the result is %s, want activeTabId front-tab and the tab front-tab", resp.GetResult().GetStructured())
	}
	if output.Tabs[0].Title != "inferred" {
		t.Errorf("Tabs[0].Title = %q, want inferred", output.Tabs[0].Title)
	}
}
