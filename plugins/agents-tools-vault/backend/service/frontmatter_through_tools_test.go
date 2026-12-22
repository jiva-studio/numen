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
	if frontmatter, isThere := note["frontmatter"]; isThere {
		t.Errorf("note_read gave the frontmatter %v, want the prose only", frontmatter)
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

func TestNoteEditKeepsTheFrontmatterAndRejectsAProseThatWouldBeginWithABlock(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	note := decodeAnswer(t, callTool(t, registry, testVault, "note_read", `{"path":"Entropy.md"}`))
	fingerprint, _ := note["fingerprint"].(string)
	callTool(t, registry, testVault, "note_edit",
		`{"path":"Entropy.md","oldText":"thermodynamic disorder","newText":"the spread of energy","fingerprint":"`+fingerprint+`"}`)
	want := entropyFrontmatter + "# Entropy\nEntropy is the spread of energy.\n## Second Law\nEntropy increases.\nSee also [[Heat]]."
	requireContent(t, v, "Entropy.md", want)

	note = decodeAnswer(t, callTool(t, registry, testVault, "note_read", `{"path":"Entropy.md"}`))
	fingerprint, _ = note["fingerprint"].(string)
	rejection := getRejectionText(t, registry, testVault, "note_edit",
		`{"path":"Entropy.md","oldText":"# Entropy","newText":"---\ntitle: Disorder\n---","fingerprint":"`+fingerprint+`"}`)
	if !strings.Contains(rejection, "frontmatter") {
		t.Errorf("note_edit that opens the prose with a frontmatter block gave the error %q, want the frontmatter block named", rejection)
	}
	requireContent(t, v, "Entropy.md", want)
}

func TestNoteCreateRejectsATextThatBeginsWithAFrontmatterBlock(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	rejection := getRejectionText(t, registry, testVault, "note_create",
		`{"title":"Radiation","text":"---\ntitle: Radiation\n---\nHeat travels as light."}`)
	if !strings.Contains(rejection, "frontmatter") {
		t.Errorf("note_create gave the error %q, want the frontmatter block named", rejection)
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
