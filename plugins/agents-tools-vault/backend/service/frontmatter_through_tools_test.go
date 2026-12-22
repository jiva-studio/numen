package service_test

import (
	"encoding/json"
	"strings"
	"testing"
)

const entropyFrontmatter = "---\nid: 01H7X1234567890ABCDEFGHJK\ntitle: Entropy Concept\n---\n"

func TestNoteReadReturnsTheProseWithoutTheFrontmatterBlock(t *testing.T) {
	_, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	note := decodeAnswer(t, callTool(t, registry, testVault, "note_read", `{"path":"Entropy.md"}`))
	if want := "# Entropy\nEntropy is thermodynamic disorder.\n## Second Law\nEntropy increases.\nSee also [[Heat]]."; note["text"] != want {
		t.Errorf("note_read gave the text %q, want the prose below the frontmatter %q", note["text"], want)
	}
	if frontmatter, isMap := note["frontmatter"].(map[string]any); !isMap || frontmatter["title"] != "Entropy Concept" {
		t.Errorf("note_read gave the frontmatter %v, want the title Entropy Concept as data", note["frontmatter"])
	}
}

func TestNoteWriteReplacesTheProseAndKeepsTheFrontmatter(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	prose := "# Entropy\nDisorder grows.\nSee also [[Heat]] and [[Temperature]].\n"
	callTool(t, registry, testVault, "note_write", `{"path":"Entropy.md","text":`+encodeString(t, prose)+`}`)
	requireContent(t, v, "Entropy.md", entropyFrontmatter+prose)
}

func TestNoteWriteRejectsATextThatBeginsWithAFrontmatterBlock(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	entropy, _ := v.ReadContent("Entropy.md")
	heat, _ := v.ReadContent("Heat.md")
	text := "---\ntitle: Heat Flow\nlinks:\n  - to: Entropy\n---\n# Heat\nHeat flows from hot to cold.\n"
	for _, path := range []string{"Entropy.md", "Heat.md", "Radiation.md"} {
		rejection := getRejectionText(t, registry, testVault, "note_write", `{"path":"`+path+`","text":`+encodeString(t, text)+`}`)
		if !strings.Contains(rejection, "frontmatter") {
			t.Errorf("note_write of %s gave the error %q, want the frontmatter block named", path, rejection)
		}
	}
	requireContent(t, v, "Entropy.md", entropy)
	requireContent(t, v, "Heat.md", heat)
	requireAbsent(t, v, "Radiation.md")
}

func TestFileReadAndFileCreateRejectNotes(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]struct{ arguments, tool string }{
		"file_read":   {`{"path":"Entropy.md"}`, "note_read"},
		"file_create": {`{"path":"Radiation.md","text":"---\ntitle: Radiation\n---\nHeat travels as light."}`, "note_write"},
	} {
		rejection := getRejectionText(t, registry, testVault, name, call.arguments)
		if !strings.Contains(rejection, call.tool) {
			t.Errorf("%s of a note gave the error %q, want %s named", name, rejection, call.tool)
		}
	}
	requireAbsent(t, v, "Radiation.md")
}

func encodeString(t *testing.T, text string) string {
	t.Helper()
	encoded, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}
