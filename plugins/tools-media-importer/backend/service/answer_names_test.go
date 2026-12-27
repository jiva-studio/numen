package service

import (
	"encoding/json"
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

func TestURLImportSchemasNameTheDownloadAndTextKeys(t *testing.T) {
	s := newImportFixture(t)
	input := getSchemaProperties(t, getToolSchema(t, s.registry, "url_import", false))
	requireKeys(t, "the input schema of url_import", input, []string{"url", "folder", "downloadVideo"}, []string{"copy"})
	output := getSchemaProperties(t, getToolSchema(t, s.registry, "url_import", true))
	requireKeys(t, "the output schema of url_import", output,
		[]string{"hasText", "downloadTaskId", "downloadError"}, []string{"nothing", "copy_task_id", "copy_error"})
}

func TestURLImportInstructionsAndDescriptionNameDownloadVideo(t *testing.T) {
	s := newImportFixture(t)
	listing, err := s.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	instructions := strings.Join(getToolSentences(listing, "url_import"), " ")
	if !strings.Contains(instructions, "downloadVideo") || strings.Contains(instructions, "Set copy") {
		t.Errorf("the instructions do not name downloadVideo in place of copy: %q", instructions)
	}
	for _, info := range listing.Tools {
		if description := info.GetDescription(); !strings.Contains(description, "downloadVideo") || strings.Contains(description, "copy set") {
			t.Errorf("the description of %s does not name downloadVideo in place of copy: %q", info.GetName(), description)
		}
	}
}

func getToolSentences(listing tools.ToolList, name string) []string {
	for _, info := range listing.Tools {
		if info.GetName() == name {
			return info.Instructions
		}
	}
	return nil
}

func TestTheImportToolTextsFollowTheRules(t *testing.T) {
	toolstest.CheckTexts(t, newImportFixture(t).registry)
}
