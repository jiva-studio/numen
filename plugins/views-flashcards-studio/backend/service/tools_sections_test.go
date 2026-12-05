package service_test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

// roughDeck is a deck with manually edited formatting: doubled blank lines and
// trailing whitespace. None of it is what the format writes, and all of it is
// preserved.
const roughDeck = "---\ntype: deck\n---\n\n" +
	"# Camelids\n\n\n" +
	"## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n\nabout 45\"\n\n" +
	roughAlpaca +
	"## Vicuna ^9wq2ktr5bd\n\n[[Animal]]\n\n### Name\n\nVicuna\n"

// roughAlpaca is the card no call below names, as its bytes stand.
const roughAlpaca = "## Alpaca ^3n8vr4tqch\n\n[[Animal]]\n\n\nsomebody's prose   \n   \n\n" +
	"### Name\n\n\nAlpaca  \n\n\n### Height\n\nabout 36\"   \n\n\n"

func roughVault() map[string]string {
	return map[string]string{"Animal.md": animalCardModel, "Animals.md": roughDeck}
}

// A deck is a file that users also edit manually, so a call that names one card
// leaves every other card byte-for-byte unchanged.
func TestAWriteReachesTheCardItNamesAndNoOther(t *testing.T) {
	for name, args := range map[string]map[string]any{
		"card_add": {
			"cardModel": "Animal",
			"values":    []map[string]string{{"field": "Name", "text": "Guanaco"}},
		},
		"card_edit": {
			"cardId": llama,
			"values": []map[string]string{{"field": "Height", "text": "about 46\""}},
		},
		"card_value_remove":   {"cardId": llama, "field": "Height"},
		"card_remove":         {"cardId": llama},
		"card_section_add":    {"name": "Others"},
		"card_section_rename": {"sectionIndex": 0, "name": "The ones with fur"},
		"card_section_remove": {"sectionIndex": 0},
	} {
		t.Run(name, func(t *testing.T) {
			session, v := newSession(t, roughVault())
			call[map[string]any](t, session, name, mergeArgs(args, map[string]any{
				"path": "Animals.md", "fingerprint": deckFingerprint(t, session, "Animals.md"),
			}))
			if content := readVaultFile(t, v, "Animals.md"); !strings.Contains(content, roughAlpaca) {
				t.Errorf("the card the call did not name was rewritten:\n%q", content)
			}
		})
	}
}

func mergeArgs(args, every map[string]any) map[string]any {
	out := make(map[string]any, len(args)+len(every))
	maps.Copy(out, args)
	maps.Copy(out, every)
	return out
}

// A section can be renamed without moving or rewriting the cards under it.
func TestASectionIsRenamedAndTheCardsBelowItStay(t *testing.T) {
	session, v := newSession(t, vault())

	call[map[string]any](t, session, "card_section_rename", map[string]any{
		"path": "Animals.md", "sectionIndex": 0, "name": "The ones with fur",
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	})

	content := readVaultFile(t, v, "Animals.md")
	if !strings.Contains(content, "# The ones with fur\n") || strings.Contains(content, "# Camelids") {
		t.Errorf("the heading was written as %q", content)
	}
	read := readCards(t, session, map[string]any{"path": "Animals.md"})
	if len(read.Sections) != 1 || read.Sections[0] != "The ones with fur" {
		t.Errorf("the deck came back with the sections %+v", read.Sections)
	}
	if read.Total != 2 || read.Cards[0].CardID != llama {
		t.Errorf("renaming a section moved cards: %+v", read.Cards)
	}
}

// A section is a name and nothing else, so removing one removes the name and
// leaves every card under it in place.
func TestASectionIsRemovedAndNoCardIs(t *testing.T) {
	session, v := newSession(t, vault())

	call[map[string]any](t, session, "card_section_remove", map[string]any{
		"path": "Animals.md", "sectionIndex": 0,
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	})

	if content := readVaultFile(t, v, "Animals.md"); strings.Contains(content, "# Camelids") {
		t.Errorf("the heading is still in the file: %q", content)
	}
	read := readCards(t, session, map[string]any{"path": "Animals.md"})
	if len(read.Sections) != 0 {
		t.Errorf("the deck came back with the sections %+v", read.Sections)
	}
	if read.Total != 2 {
		t.Errorf("removing a section removed cards: the deck holds %d", read.Total)
	}
	if response := getToolError(t, session, "card_section_remove", map[string]any{
		"path": "Animals.md", "sectionIndex": 0,
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	}); !strings.Contains(response, "section not found") {
		t.Errorf("removing a section twice was answered %q", response)
	}
}

type readCardModelResult struct {
	Path      string   `json:"path"`
	Title     string   `json:"title"`
	Fields    []string `json:"fields"`
	Templates []struct {
		Name  string `json:"name"`
		Front string `json:"front"`
		Back  string `json:"back"`
	} `json:"templates"`
	Fingerprint string `json:"fingerprint"`
}

func readCardModel(t *testing.T, s *session, path string) readCardModelResult {
	t.Helper()
	return call[readCardModelResult](t, s, "card_model_read", map[string]any{"path": path})
}

// A card model is read as its declared fields and card templates, and edited in
// place while preserving its existing structure and checking the file stat.
func TestACardModelIsReadAndEditedInPlace(t *testing.T) {
	session, v := newSession(t, vault())

	s := readCardModel(t, session, "Animal.md")
	if s.Title != "Animal" || s.Path != "Animal.md" {
		t.Fatalf("card model title = %q, path = %q", s.Title, s.Path)
	}
	if len(s.Fields) != 3 || s.Fields[0] != "Name" || s.Fields[1] != "Height" || s.Fields[2] != "Life span" {
		t.Fatalf("card model fields = %+v", s.Fields)
	}
	if len(s.Templates) != 1 || s.Templates[0].Name != "Recognize" || s.Templates[0].Front != "{{Name}}" || s.Templates[0].Back != "{{Height}}" {
		t.Fatalf("card model templates = %+v", s.Templates)
	}
	if s.Fingerprint == "" {
		t.Fatal("card model fingerprint is empty")
	}

	outcome := call[struct {
		Path        string `json:"path"`
		Fingerprint string `json:"fingerprint"`
		Cards       int    `json:"total"`
	}](t, session, "card_model_edit", map[string]any{
		"path":        "Animal.md",
		"fields":      []string{"Name", "Weight"},
		"templates":   []map[string]string{{"name": "Recognize", "front": "{{Name}}", "back": "{{Weight}}"}},
		"fingerprint": s.Fingerprint,
	})
	if outcome.Path != "Animal.md" || outcome.Fingerprint == "" || outcome.Fingerprint == s.Fingerprint || outcome.Cards != 0 {
		t.Fatalf("edit outcome = %+v", outcome)
	}

	updated := readCardModel(t, session, "Animal.md")
	if len(updated.Fields) != 2 || updated.Fields[1] != "Weight" {
		t.Fatalf("updated fields = %+v", updated.Fields)
	}
	if len(updated.Templates) != 1 || updated.Templates[0].Back != "{{Weight}}" {
		t.Fatalf("updated templates = %+v", updated.Templates)
	}
	if updated.Fingerprint != outcome.Fingerprint {
		t.Fatalf("updated fingerprint = %q, expected %q", updated.Fingerprint, outcome.Fingerprint)
	}

	fileContent := readVaultFile(t, v, "Animal.md")
	if !strings.Contains(fileContent, "Weight") || strings.Contains(fileContent, "Life span") {
		t.Fatalf("file content on disk: %s", fileContent)
	}

	response := getToolError(t, session, "card_model_edit", map[string]any{
		"path":        "Animal.md",
		"fields":      []string{"Name"},
		"templates":   []map[string]string{{"name": "Recognize", "front": "{{Name}}", "back": ""}},
		"fingerprint": s.Fingerprint,
	})
	if response == "" {
		t.Error("stale fingerprint edit was not rejected")
	}
}

// Reading a non-card model note as a card model fails.
func TestCardModelRead_ErrorsOnNonCardModel(t *testing.T) {
	session, _ := newSession(t, vault())

	response := getToolError(t, session, "card_model_read", map[string]any{
		"path": "Entropy.md",
	})
	if !strings.Contains(response, "not a card model") {
		t.Errorf("reading non-card model was answered %q", response)
	}
}

func TestCardToolsLimitsAndEdgeCases(t *testing.T) {
	notes := vault()
	notes["Titled.md"] = titled
	notes["EmptyModel.md"] = "---\ntype: card-model\n---\n"
	notes["DeckA.md"] = "---\ntype: deck\n---\n\n## One ^k7m2xq9fzp\n\n[[Animal]]\n\n### Height\n\n1\n"
	notes["DeckB.md"] = "---\ntype: deck\n---\n\n## Two ^zpqrstvwxy\n\n[[Animal]]\n\n### Height\n\n2\n"
	session, v := newSession(t, notes)

	// card_model_list limit == 50 succeeds, limit == 51 fails, limit == 1 returns 1 item.
	list50 := call[struct {
		CardModels []map[string]any `json:"cardModels"`
		Total      int              `json:"total"`
	}](t, session, "card_model_list", map[string]any{"limit": 50})
	if list50.Total != 3 || len(list50.CardModels) != 3 {
		t.Fatalf("unexpected list50: %+v", list50)
	}
	list1 := call[struct {
		CardModels []map[string]any `json:"cardModels"`
		Total      int              `json:"total"`
	}](t, session, "card_model_list", map[string]any{"limit": 1})
	if list1.Total != 3 || len(list1.CardModels) != 1 {
		t.Fatalf("unexpected list1: %+v", list1)
	}
	if msg := getToolError(t, session, "card_model_list", map[string]any{"limit": 51}); !strings.Contains(msg, "at most 50") {
		t.Fatalf("unexpected limit 51 error: %q", msg)
	}

	// card_read limit == 50 succeeds.
	if read50 := readCards(t, session, map[string]any{"path": "Animals.md", "limit": 50}); len(read50.Cards) != 2 {
		t.Fatalf("unexpected read50: %+v", read50)
	}

	// card_model_read on titled card model keeps explicit title, on empty fields returns empty slice, on missing fails.
	readTitled := readCardModel(t, session, "Titled.md")
	if readTitled.Title != "Beast" {
		t.Fatalf("expected title Beast, got %q", readTitled.Title)
	}
	readEmpty := readCardModel(t, session, "EmptyModel.md")
	if readEmpty.Fields == nil || len(readEmpty.Fields) != 0 {
		t.Fatalf("expected empty non-nil fields slice, got %v", readEmpty.Fields)
	}
	if msg := getToolError(t, session, "card_model_read", map[string]any{"path": "Missing.md"}); !strings.Contains(msg, "no note") {
		t.Fatalf("unexpected missing card_model_read error: %q", msg)
	}

	// card_model_edit error branches.
	for _, tc := range []struct{ path, fingerprint, want, label string }{
		{"Animal.md", "", "fingerprint", "fingerprint"},
		{"Missing.md", strings.Repeat("0", 64), "no note", "missing"},
		{"Entropy.md", strings.Repeat("0", 64), "not a card model", "not a card model"},
	} {
		msg := getToolError(t, session, "card_model_edit", map[string]any{
			"path": tc.path, "fields": []string{"Name"}, "templates": []any{}, "fingerprint": tc.fingerprint,
		})
		if !strings.Contains(msg, tc.want) {
			t.Fatalf("expected %s error, got %q", tc.label, msg)
		}
	}

	// Oversized card_add and card_edit, and invalid fingerprint on writeDeck.
	huge := strings.Repeat("x", (4<<20)+1)
	for tool, target := range map[string]map[string]any{
		"card_add":  {"cardModel": "Animal"},
		"card_edit": {"cardId": llama},
	} {
		args := map[string]any{
			"path":        "Animals.md",
			"values":      []map[string]string{{"field": "Name", "text": huge}},
			"fingerprint": strings.Repeat("0", 64),
		}
		maps.Copy(args, target)
		if msg := getToolError(t, session, tool, args); !strings.Contains(msg, "more than this writes at once") {
			t.Fatalf("expected size error on %s, got %q", tool, msg)
		}
	}
	if msg := getToolError(t, session, "card_section_add", map[string]any{
		"path": "Animals.md", "name": "Sec", "fingerprint": "",
	}); !strings.Contains(msg, "fingerprint") {
		t.Fatalf("expected fingerprint error on card_section_add, got %q", msg)
	}

	// Remove DeckA.md and DeckB.md from disk so card_field_rename returns 2 items in failedDecks.
	if err := os.Remove(filepath.Join(v.Path, "DeckA.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(v.Path, "DeckB.md")); err != nil {
		t.Fatal(err)
	}
	renameOut := call[struct {
		FailedDecks []string `json:"failedDecks"`
	}](t, session, "card_field_rename", map[string]any{
		"path": "Animal.md", "from": "Height", "to": "Stature",
	})
	if len(renameOut.FailedDecks) != 2 {
		t.Fatalf("expected 2 failedDecks, got %+v", renameOut.FailedDecks)
	}
}

// The tools that read the cards are read-only and the ones that change them read-write.
func TestTools_Effect(t *testing.T) {
	reads, writes := tools.ReadOnly, tools.ReadWrite
	want := map[string]tools.Effect{
		"card_current_get":    reads,
		"card_model_list":     reads,
		"card_model_read":     reads,
		"card_read":           reads,
		"card_add":            writes,
		"card_edit":           writes,
		"card_value_remove":   writes,
		"card_remove":         writes,
		"card_section_add":    writes,
		"card_section_rename": writes,
		"card_section_remove": writes,
		"card_deck_create":    writes,
		"card_model_create":   writes,
		"card_model_edit":     writes,
		"card_field_rename":   writes,
	}
	session, _ := newSession(t, vault())

	got := map[string]tools.Effect{}
	for _, one := range session.list(t) {
		got[one.GetName()] = one.GetEffect()
	}

	if len(got) != len(want) {
		t.Errorf("the plugin offers %d tools, and %d are expected", len(got), len(want))
	}
	for name, expected := range want {
		if got[name] != expected {
			t.Errorf("%s has the effect %v, want %v", name, got[name], expected)
		}
	}
}
