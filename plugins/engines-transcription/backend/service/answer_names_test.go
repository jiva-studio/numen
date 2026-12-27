package service

import (
	"encoding/json"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
)

func decodeAnswer(t *testing.T, structured []byte) map[string]any {
	t.Helper()
	var answer map[string]any
	if err := json.Unmarshal(structured, &answer); err != nil {
		t.Fatalf("unmarshal %s: %v", structured, err)
	}
	return answer
}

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

func TestTranscriptCreateReturnsTheTaskIDKey(t *testing.T) {
	s := newWire(t)
	res, err := s.registry.InvokeTool(t.Context(), tools.Call{
		VaultID: "Lectures", Name: "transcript_create", Arguments: []byte(`{"path":"` + lecture + `"}`),
	})
	if err != nil || res.GetResult().GetIsError() {
		t.Fatalf("transcript_create was rejected: %v %s", err, res.GetResult().GetText())
	}
	answer := decodeAnswer(t, res.GetResult().GetStructured())
	requireKeys(t, "the answer of transcript_create", answer, []string{"taskId", "path", "state"}, []string{"task_id"})
	if want := "transcription:Lectures:" + lecture; answer["taskId"] != want {
		t.Errorf("taskId = %v, want %s", answer["taskId"], want)
	}
	close(s.recognizer.release)
	s.waitUntilNoTask(t)

	schema := getToolSchema(t, s.registry, "transcript_create", true)
	requireKeys(t, "the output schema of transcript_create", getSchemaProperties(t, schema), []string{"taskId"}, []string{"task_id"})
}

func getToolSentences(listing tools.ToolList, name string) []string {
	for _, info := range listing.Tools {
		if info.GetName() == name {
			return info.Instructions
		}
	}
	return nil
}

func TestTheTranscriptionToolTextsFollowTheRules(t *testing.T) {
	toolstest.CheckTexts(t, newWire(t).registry)
}
