package service_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
)

func requireKeys(t *testing.T, what string, object map[string]any, want, absent []string) {
	t.Helper()
	for _, key := range want {
		if _, ok := object[key]; !ok {
			t.Errorf("%s has no key %q: %v", what, key, object)
		}
	}
	for _, key := range absent {
		if _, ok := object[key]; ok {
			t.Errorf("%s has the key %q: %v", what, key, object)
		}
	}
}

func getToolSchema(t *testing.T, registry *tools.Registry, name string, isOutput bool) map[string]any {
	t.Helper()
	listing, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range listing.Tools {
		if info.GetName() != name {
			continue
		}
		raw := info.GetInputSchema()
		if isOutput {
			raw = info.GetOutputSchema()
		}
		var schema map[string]any
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatalf("schema of %s: %v in %s", name, err, raw)
		}
		return schema
	}
	t.Fatalf("no tool %s is registered", name)
	return nil
}

func getSchemaProperties(t *testing.T, schema map[string]any, path ...string) map[string]any {
	t.Helper()
	node := schema
	for _, name := range path {
		properties, hasProperties := node["properties"].(map[string]any)
		if !hasProperties {
			t.Fatalf("the schema has no properties before %q along %v", name, path)
		}
		next, ok := properties[name].(map[string]any)
		if !ok {
			t.Fatalf("the schema has no property %q along %v", name, path)
		}
		if items, isArray := next["items"].(map[string]any); isArray {
			next = items
		}
		node = next
	}
	properties, ok := node["properties"].(map[string]any)
	if !ok {
		t.Fatalf("the schema has no properties at the end of %v", path)
	}
	return properties
}

func requireExactKeys(t *testing.T, what string, object map[string]any, want ...string) {
	t.Helper()
	got := slices.Sorted(maps.Keys(object))
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s has the keys %v, want %v", what, got, want)
	}
}

func TestWindowToolOutputsHaveExactlyTheKeysOfTheContract(t *testing.T) {
	w := newWindowTools(t)
	tabKeys := []string{"tabId", "kind", "path", "title", "place", "isActive"}
	placeKeys := []string{"page", "pageCount", "positionSeconds", "cfi", "chapter"}
	for _, c := range []struct {
		tool string
		path []string
		want []string
	}{
		{"window_tab_list", nil, []string{"tabs", "activeTabId"}},
		{"window_tab_list", []string{"tabs"}, tabKeys},
		{"window_tab_list", []string{"tabs", "place"}, placeKeys},
		{"window_tab_activate", nil, []string{"tab"}},
		{"window_tab_activate", []string{"tab"}, tabKeys},
		{"note_focus", nil, []string{"note"}},
		{"note_focus", []string{"note"}, []string{"path", "title", "id"}},
		{"source_focus", nil, []string{"path", "highlightCount"}},
		{"note_edit_preview", nil, []string{"path", "diff", "additions", "deletions"}},
	} {
		schema := getToolSchema(t, w.registry, c.tool, true)
		requireExactKeys(t, "the output schema of "+strings.Join(append([]string{c.tool}, c.path...), "."), getSchemaProperties(t, schema, c.path...), c.want...)
	}
}

func TestTheWindowToolTextsFollowTheRules(t *testing.T) {
	toolstest.CheckTexts(t, newWindowTools(t).registry)
}
