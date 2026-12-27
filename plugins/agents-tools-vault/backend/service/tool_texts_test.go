package service_test

import (
	"encoding/json"
	"regexp"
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

func TestVaultListDescriptionDoesNotNameTheShowingKey(t *testing.T) {
	registry := newToolHost(t).registry
	listing, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range listing.Tools {
		if info.GetName() == "vault_list" && strings.Contains(info.GetDescription(), "showing") {
			t.Errorf("the description of vault_list names showing: %s", info.GetDescription())
		}
	}
}

func TestLibrarySearchFolderHasTheDescriptionOfTheNoteListFolder(t *testing.T) {
	registry := newToolHost(t).registry
	getDescription := func(tool string) string {
		folder, ok := getSchemaProperties(t, getToolSchema(t, registry, tool, false))["folder"].(map[string]any)
		if !ok {
			t.Fatalf("the input schema of %s has no folder", tool)
		}
		description, isText := folder["description"].(string)
		if !isText {
			t.Fatalf("the folder of %s has no description: %v", tool, folder)
		}
		return description
	}
	if search, list := getDescription("library_search"), getDescription("note_list"); search != list {
		t.Errorf("the folder of library_search is described as %q, want the text of note_list %q", search, list)
	}
}

func TestLibraryReadDescriptionNamesRecognitionAndTranscription(t *testing.T) {
	registry := newToolHost(t).registry
	listing, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range listing.Tools {
		if info.GetName() != "library_read" {
			continue
		}
		description := info.GetDescription()
		if strings.Contains(description, "names the tool") {
			t.Errorf("the description of library_read is %q, want no error that names a tool", description)
		}
		if !strings.Contains(description, "recognized") || !strings.Contains(description, "transcribed") {
			t.Errorf("the description of library_read is %q, want the file recognized or transcribed first", description)
		}
	}
}

func TestVaultProblemListNamesTheChecksInItsDescriptionOnly(t *testing.T) {
	registry := newToolHost(t).registry
	listing, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	checks := []string{"parse", "frontmatter", "ambiguous", "dangling"}
	for _, info := range listing.Tools {
		if info.GetName() != "vault_problem_list" {
			continue
		}
		for _, check := range checks {
			if !regexp.MustCompile(`\b` + check + `\b`).MatchString(info.GetDescription()) {
				t.Errorf("the description of vault_problem_list does not name the check %s: %q", check, info.GetDescription())
			}
		}
	}
	field, ok := getSchemaProperties(t, getToolSchema(t, registry, "vault_problem_list", false))["checks"].(map[string]any)
	if !ok {
		t.Fatal("the input schema of vault_problem_list has no checks")
	}
	description, isText := field["description"].(string)
	if !isText {
		t.Fatalf("the checks of vault_problem_list have no description: %v", field)
	}
	for _, check := range checks {
		if regexp.MustCompile(`\b` + check + `\b`).MatchString(description) {
			t.Errorf("the checks of vault_problem_list are described as %q, which names the check %s", description, check)
		}
	}
	for _, tool := range listVaultTools(t).Tools {
		if tool.Name != "vault_problem_list" {
			continue
		}
		for _, sentence := range tool.Instructions {
			for _, check := range checks[:3] {
				if regexp.MustCompile(`\b` + check + `\b`).MatchString(sentence) {
					t.Errorf("an instruction of vault_problem_list names the check %s: %q", check, sentence)
				}
			}
		}
	}
}

func TestVaultInstructionsNameTheKeysInCamelCase(t *testing.T) {
	instructions := joinToolInstructions(listVaultTools(t))
	for _, want := range []string{"`uri`", "kinds", "isCurrent"} {
		if !strings.Contains(instructions, want) {
			t.Errorf("the instructions do not name %q:\n%s", want, instructions)
		}
	}
	for _, old := range []string{"showing", "path_prefix", "pathPrefix", "next_offset", "next_start", "is_current", "note_count"} {
		if strings.Contains(instructions, old) {
			t.Errorf("the instructions name %q:\n%s", old, instructions)
		}
	}
}

func TestTheDescriptionsSayWhichToolReadsWhat(t *testing.T) {
	registry := newToolHost(t).registry
	infos, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*tools.ToolInfo{}
	for _, info := range infos.Tools {
		byName[info.GetName()] = info
	}
	for name, mentions := range map[string][]string{
		"note_search":    {"library_search"},
		"library_search": {"note_search", "PDF", "transcript"},
		"library_read":   {"text version"},
	} {
		info := byName[name]
		if info == nil {
			t.Fatalf("%s is not listed", name)
		}
		for _, want := range mentions {
			if !strings.Contains(info.GetDescription(), want) {
				t.Errorf("the description of %s is %q, want %q in it", name, info.GetDescription(), want)
			}
		}
	}
	for _, name := range []string{"library_search", "library_read"} {
		if effect := byName[name].GetEffect(); effect != tools.ReadOnly {
			t.Errorf("%s has the effect %v, want read-only", name, effect)
		}
	}
}

func TestLibraryReadLengthStatesThePlainTextFileLimit(t *testing.T) {
	registry := newToolHost(t).registry
	length, ok := getSchemaProperties(t, getToolSchema(t, registry, "library_read", false))["length"].(map[string]any)
	if !ok {
		t.Fatal("library_read has no length property")
	}
	description, ok := length["description"].(string)
	if !ok {
		t.Fatalf("the length of library_read has no description: %v", length)
	}
	for _, want := range []string{"20000", "50000", "16000"} {
		if !strings.Contains(description, want) {
			t.Errorf("the length of library_read does not state %s: %q", want, description)
		}
	}
}

func TestNoteMoveSchemaRequiresTheFolderAndNamesTheVaultRootSlash(t *testing.T) {
	registry := newToolHost(t).registry
	schema := getToolSchema(t, registry, "note_move", false)
	required, ok := schema["required"].([]any)
	if !ok {
		t.Fatalf("the input schema of note_move has no required list: %v", schema)
	}
	for _, name := range []string{"paths", "folder"} {
		if !slices.Contains(required, any(name)) {
			t.Errorf("the input schema of note_move requires %v, want %s among them", required, name)
		}
	}
	folder, ok := getSchemaProperties(t, schema)["folder"].(map[string]any)
	if !ok {
		t.Fatalf("the input schema of note_move has no folder property: %v", schema)
	}
	description, isText := folder["description"].(string)
	if !isText {
		t.Fatalf("the folder of note_move has no description: %v", folder)
	}
	if !strings.Contains(description, `"/"`) || !strings.Contains(description, "vault root") {
		t.Errorf("the folder of note_move is described as %q, want it to name \"/\" as the vault root", description)
	}

	listing, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range listing.Tools {
		if info.GetName() != "note_move" {
			continue
		}
		if text := info.GetDescription(); !strings.Contains(text, `"/"`) || !strings.Contains(text, "vault root") {
			t.Errorf("the description of note_move is %q, want it to name \"/\" as the vault root", text)
		}
		if text := info.GetDescription(); strings.Contains(text, "empty or absent") {
			t.Errorf("the description of note_move is %q, want no empty or absent folder", text)
		}
	}
}

func TestTheInputOfNoteEditHasNoFingerprintAndTheInputOfNoteWriteHasOne(t *testing.T) {
	registry := newToolHost(t).registry
	requireKeys(t, "the input schema of note_edit", getSchemaProperties(t, getToolSchema(t, registry, "note_edit", false)),
		[]string{"path", "oldText", "newText"}, []string{"fingerprint"})
	requireKeys(t, "the input schema of note_write", getSchemaProperties(t, getToolSchema(t, registry, "note_write", false)),
		[]string{"path", "text", "fingerprint"}, nil)
}

func TestTheVaultToolTextsFollowTheRules(t *testing.T) {
	toolstest.CheckTexts(t, newToolHost(t).registry)
}
