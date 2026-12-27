package service_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
)

const animalCardModel = "---\ntype: card-model\nfields:\n  - Name\n  - Height\n  - Life span\n---\n\n" +
	"## Recognize\n\n### Front\n\n{{Name}}\n\n### Back\n\n{{Height}}\n"

const toolsDeck = "---\ntype: deck\n---\n\n" +
	"# Camelids\n\n" +
	"## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n\nabout 45\"\n\n" +
	"## Alpaca ^3n8vr4tqch\n\nsomebody's prose\n\n### Name\n\nAlpaca\n\n### Height\n\nabout 36\"\n"

// llama is the id of the first card of the deck.
const llama = "k7m2xq9fzp"

func vault() vaulttest.Notes {
	return vaulttest.Notes{
		"Animal.md":  vaulttest.NewCardModel("Animal", animalCardModel),
		"Animals.md": vaulttest.NewDeck(toolsDeck),
		"Entropy.md": vaulttest.NewPage("Entropy", "# Entropy\n"),
	}
}

func TestToolsReportWhyACallFailed(t *testing.T) {
	stale := strings.Repeat("0", 64)
	huge := strings.Repeat("x", (4<<20)+1)
	for _, c := range []struct {
		name string
		tool string
		args map[string]any
		want string
	}{
		{"card models over the limit", "card_model_list", map[string]any{"limit": 51}, "at most 50"},
		{"cards over the limit", "card_read", map[string]any{"path": "Animals.md", "limit": 51}, "at most 50"},
		{"reading the cards of a path without a note", "card_read", map[string]any{"path": "Missing.md"}, "no note"},
		{"reading a card model at a path without a note", "card_model_read", map[string]any{"path": "Missing.md"}, "no note"},
		{"reading a note that is not a card model", "card_model_read", map[string]any{"path": "Entropy.md"}, "not a card model"},
		{
			"editing a card model without a fingerprint", "card_model_edit",
			map[string]any{"path": "Animal.md", "fields": []string{"Name"}, "templates": []any{}, "fingerprint": ""}, "fingerprint",
		},
		{
			"editing a card model that changed since the read", "card_model_edit",
			map[string]any{"path": "Animal.md", "fields": []string{"Name"}, "templates": []any{}, "fingerprint": stale}, "changed",
		},
		{
			"editing a card model at a path without a note", "card_model_edit",
			map[string]any{"path": "Missing.md", "fields": []string{"Name"}, "templates": []any{}, "fingerprint": stale}, "no note",
		},
		{
			"editing a note that is not a card model", "card_model_edit",
			map[string]any{"path": "Entropy.md", "fields": []string{"Name"}, "templates": []any{}, "fingerprint": stale}, "not a card model",
		},
		{
			"adding a card over the size limit", "card_add",
			map[string]any{"path": "Animals.md", "cardModel": "Animal", "values": []map[string]string{{"field": "Name", "text": huge}}, "fingerprint": stale},
			"more than this writes at once",
		},
		{
			"editing a card over the size limit", "card_edit",
			map[string]any{"path": "Animals.md", "cardId": llama, "values": []map[string]string{{"field": "Name", "text": huge}}, "fingerprint": stale},
			"more than this writes at once",
		},
		{
			"adding a card to a deck that changed since the read", "card_add",
			map[string]any{"path": "Animals.md", "cardModel": "Animal", "values": []map[string]string{{"field": "Name", "text": "Okapi"}}, "fingerprint": stale},
			"changed",
		},
		{
			"editing a deck without a fingerprint", "card_section_add",
			map[string]any{"path": "Animals.md", "name": "Others", "fingerprint": ""}, "fingerprint",
		},
		{
			"editing a deck that changed since the read", "card_section_add",
			map[string]any{"path": "Animals.md", "name": "Others", "fingerprint": stale}, "changed",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			session, _ := newSession(t, vault())

			if got := getToolError(t, session, c.tool, c.args); !strings.Contains(got, c.want) {
				t.Errorf("%s answered %q, want the text %q", c.tool, got, c.want)
			}
		})
	}
}

func TestCardReadReturnsAsManyCardsAsTheLimit(t *testing.T) {
	session, _ := newSession(t, vault())

	answer := call[struct {
		Cards []struct {
			CardID string `json:"cardId"`
		} `json:"cards"`
		Total int `json:"total"`
	}](t, session, "card_read", map[string]any{"path": "Animals.md", "limit": 1})

	if len(answer.Cards) != 1 || answer.Cards[0].CardID != llama || answer.Total != 2 {
		t.Errorf("the answer is %+v, want the first of the two cards", answer)
	}
}

// The rename an agent calls is built with a bound on the decks of the vault.
func TestCardFieldRenameFailsInAVaultOfMoreThan200Decks(t *testing.T) {
	notes := vault()
	for i := range 200 {
		notes[fmt.Sprintf("Deck %d.md", i)] = vaulttest.NewDeck("---\ntype: deck\n---\n\n# Deck\n")
	}
	session, _ := newSession(t, notes)

	got := getToolError(t, session, "card_field_rename", map[string]any{
		"path": "Animal.md", "from": "Height", "to": "Shoulder height",
	})

	for _, count := range []string{"201", "200"} {
		if !strings.Contains(got, count) {
			t.Errorf("card_field_rename answered %q, want the count %s", got, count)
		}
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

// The list of card models reports its ceiling. A ceiling that is not reported
// makes a truncated list look like the whole vault.
func TestTheListOfCardModelsReturnsItsCeiling(t *testing.T) {
	session, _ := newSession(t, vault())

	var response string
	for _, tool := range session.list(t) {
		if tool.GetName() != "card_model_list" {
			continue
		}
		response = tool.GetDescription() + string(tool.GetInputSchema())
	}
	if response == "" {
		t.Fatal("card_model_list is not among the tools")
	}
	if strings.Contains(response, "all of them") || strings.Contains(response, "Every card model in the vault") {
		t.Errorf("the list answers with at most fifty and says it answers with every one:\n%s", response)
	}
	if !strings.Contains(response, "50") {
		t.Errorf("the ceiling the list answers under is not said:\n%s", response)
	}
}
