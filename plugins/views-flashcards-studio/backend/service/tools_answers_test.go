package service_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
)

const herdDeck = "---\nid: 01J8F3K2M9QRSTVWXYZ012\ntype: deck\n---\n\n" +
	"# Camelids\n\n" +
	"## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n\nabout 45\"\n\n" +
	alpacaCard +
	"# Bovids\n\n" +
	"## Bison ^p4r7t2wxk9\n\n[[Animal]]\n\n### Name\n\nBison\n"

// alpacaCard has no card model, and its text ends with spaces no write of another card removes.
const alpacaCard = "## Alpaca ^3n8vr4tqch\n\nsomebody's prose  \n\n### Name\n\nAlpaca\n\n"

func getHerds() vaulttest.Notes {
	return vaulttest.Notes{
		"Animal.md": vaulttest.NewCardModel("Animal", animalCardModel),
		"Rock.md": vaulttest.NewCardModel("Mineral", "---\ntype: card-model\ntitle: Mineral\nfields:\n  - Name\n---\n\n"+
			"## Recall\n\n### Front\n\n{{Name}}\n\n### Back\n\nA rock\n", "Rock"),
		"Sketch.md": vaulttest.NewCardModel("Sketch", "---\ntype: card-model\n---\n"),
		"Herd.md":   vaulttest.NewDeck(herdDeck),
		"Flock.md":  vaulttest.NewDeck("---\ntype: deck\n---\n\n## Emu ^zpqrstvwxy\n\n[[Animal]]\n\n### Height\n\nabout 70\"\n"),
	}
}

// toolCase is one call of a tool: the arguments, the whole answer, and a text of the file at path after the call.
// HASH in the arguments is the hash of the file at path before the call, and in the answer after it. NEW in the
// answer and in the text is the identifier the call created.
type toolCase struct {
	name      string
	tool      string
	arguments string
	context   map[string]string
	missing   string
	answer    string
	path      string
	contains  string
	lacks     string
}

func getReadCases() []toolCase {
	const llamaCard = `{"cardId":"k7m2xq9fzp","sectionIndex":0,"cardModel":"Animal","values":[
		{"field":"Name","text":"Llama"},{"field":"Height","text":"about 45\""}]}`
	const bisonCard = `{"cardId":"p4r7t2wxk9","sectionIndex":1,"cardModel":"Animal","values":[{"field":"Name","text":"Bison"}]}`
	const deckOfThree = `"sections":["Camelids","Bovids"],"total":3,"fingerprint":"HASH","problems":[{"cardIndex":1,
		"message":"the first paragraph of this card is not a lone wikilink, so it names no card model"}]`
	return []toolCase{{
		name: "card_current_get returns the card of the call context", tool: "card_current_get", arguments: `{}`,
		context: map[string]string{
			"md.numen.views.flashcards.studio/deck":     "Rivers.md",
			"md.numen.views.flashcards.studio/card":     "w4r8t2mnqz",
			"md.numen.views.flashcards.studio/template": "Recall",
		},
		answer: `{"path":"Rivers.md","cardId":"w4r8t2mnqz","templateName":"Recall"}`,
	}, {
		name: "card_current_get returns no card without a call context", tool: "card_current_get", arguments: `{}`,
		answer: `{"path":""}`,
	}, {
		name: "card_model_list names a card model after its file", tool: "card_model_list", arguments: `{"limit":50}`,
		answer: `{"total":3,"cardModels":[
			{"path":"Animal.md","name":"Animal","title":"Animal","fields":["Name","Height","Life span"]},
			{"path":"Rock.md","name":"Rock","title":"Mineral","fields":["Name"]},
			{"path":"Sketch.md","name":"Sketch","title":"Sketch"}]}`,
	}, {
		name: "card_model_list returns the total of a cut list", tool: "card_model_list", arguments: `{"limit":1}`,
		answer: `{"total":3,"cardModels":[{"path":"Animal.md","name":"Animal","title":"Animal","fields":["Name","Height","Life span"]}]}`,
	}, {
		name: "card_model_read returns the fields and the templates", tool: "card_model_read",
		arguments: `{"path":"Animal.md"}`, path: "Animal.md",
		answer: `{"path":"Animal.md","title":"Animal","fields":["Name","Height","Life span"],
			"templates":[{"name":"Recognize","front":"{{Name}}","back":"{{Height}}"}],"fingerprint":"HASH"}`,
	}, {
		name: "card_model_read returns the title of the note", tool: "card_model_read",
		arguments: `{"path":"Rock.md"}`, path: "Rock.md",
		answer: `{"path":"Rock.md","title":"Mineral","fields":["Name"],
			"templates":[{"name":"Recall","front":"{{Name}}","back":"A rock"}],"fingerprint":"HASH"}`,
	}, {
		name: "card_model_read returns an empty list for no fields", tool: "card_model_read",
		arguments: `{"path":"Sketch.md"}`, path: "Sketch.md",
		answer: `{"path":"Sketch.md","title":"Sketch","fields":[],"templates":[],"fingerprint":"HASH"}`,
	}, {
		name: "card_read returns the cards, the sections and the problems", tool: "card_read",
		arguments: `{"path":"Herd.md","limit":50}`, path: "Herd.md",
		answer: `{"cards":[` + llamaCard + `,
			{"cardId":"3n8vr4tqch","sectionIndex":0,"values":[{"field":"Name","text":"Alpaca"}]},` + bisonCard + `],` + deckOfThree + `}`,
	}, {
		name: "card_read returns the cards from the offset to the limit", tool: "card_read",
		arguments: `{"path":"Herd.md","offset":2,"limit":1}`, path: "Herd.md",
		answer: `{"cards":[` + bisonCard + `],` + deckOfThree + `}`,
	}, {
		name: "card_read returns the requested fields of one card", tool: "card_read",
		arguments: `{"path":"Herd.md","cardId":"k7m2xq9fzp","offset":5,"limit":500,"fields":["Height"]}`, path: "Herd.md",
		answer: `{"cards":[{"cardId":"k7m2xq9fzp","sectionIndex":0,"cardModel":"Animal","values":[{"field":"Height","text":"about 45\""}]}],` +
			deckOfThree + `}`,
	}}
}

func getDeckEditCases() []toolCase {
	return []toolCase{{
		name: "card_add writes the card into the section", tool: "card_add",
		arguments: `{"path":"Herd.md","cardModel":"Animal","sectionIndex":0,"fingerprint":"HASH",
			"values":[{"field":"Name","text":"Guanaco"},{"field":"Height","text":"about 43\""}]}`,
		answer: `{"path":"Herd.md","fingerprint":"HASH","total":4,"cardId":"NEW"}`, path: "Herd.md",
		contains: alpacaCard + "## Guanaco ^NEW\n\n[[Animal]]\n\n### Name\n\nGuanaco\n\n### Height\n\nabout 43\"\n\n# Bovids\n",
	}, {
		name: "card_edit writes the values and the card model", tool: "card_edit",
		arguments: `{"path":"Herd.md","cardId":"p4r7t2wxk9","cardModel":"Rock","fingerprint":"HASH",
			"values":[{"field":"Name","text":"Basalt"}]}`,
		answer: `{"path":"Herd.md","fingerprint":"HASH","total":3}`, path: "Herd.md",
		contains: alpacaCard + "# Bovids\n\n## Basalt ^p4r7t2wxk9\n\n[[Rock]]\n\n### Name\n\nBasalt\n", lacks: "Bison",
	}, {
		name: "card_value_remove removes the field of the card", tool: "card_value_remove",
		arguments: `{"path":"Herd.md","cardId":"k7m2xq9fzp","field":"Height","fingerprint":"HASH"}`,
		answer:    `{"path":"Herd.md","fingerprint":"HASH","total":3}`, path: "Herd.md",
		contains: "## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n" + alpacaCard, lacks: "### Height",
	}, {
		name: "card_remove removes the card", tool: "card_remove",
		arguments: `{"path":"Herd.md","cardId":"k7m2xq9fzp","fingerprint":"HASH"}`,
		answer:    `{"path":"Herd.md","fingerprint":"HASH","total":2}`, path: "Herd.md",
		contains: "# Camelids\n\n" + alpacaCard, lacks: "Llama",
	}, {
		name: "card_section_add adds the section at the end", tool: "card_section_add",
		arguments: `{"path":"Herd.md","name":"Others","fingerprint":"HASH"}`,
		answer:    `{"path":"Herd.md","fingerprint":"HASH","total":3}`, path: "Herd.md",
		contains: "### Name\n\nBison\n\n# Others\n",
	}, {
		name: "card_section_rename renames the section of the index", tool: "card_section_rename",
		arguments: `{"path":"Herd.md","sectionIndex":1,"name":"Cattle","fingerprint":"HASH"}`,
		answer:    `{"path":"Herd.md","fingerprint":"HASH","total":3}`, path: "Herd.md",
		contains: alpacaCard + "# Cattle\n\n## Bison", lacks: "# Bovids",
	}, {
		name: "card_section_remove removes the section of the index", tool: "card_section_remove",
		arguments: `{"path":"Herd.md","sectionIndex":1,"fingerprint":"HASH"}`,
		answer:    `{"path":"Herd.md","fingerprint":"HASH","total":3}`, path: "Herd.md",
		contains: "# Camelids\n\n## Llama", lacks: "# Bovids",
	}, {
		name: "card_deck_create creates the deck in the folder", tool: "card_deck_create",
		arguments: `{"title":"Terms","folder":"decks"}`,
		answer:    `{"path":"decks/Terms.md","id":"NEW","title":"Terms"}`, path: "decks/Terms.md",
		contains: "id: NEW\ntype: deck\n",
	}}
}

func getCardModelEditCases() []toolCase {
	return []toolCase{{
		name: "card_model_create creates the card model with its templates", tool: "card_model_create",
		arguments: `{"title":"Term","folder":"models","fields":["Word","Meaning"],
			"templates":[{"name":"Recall","front":"{{Word}}","back":"{{Meaning}}"}]}`,
		answer: `{"path":"models/Term.md","id":"NEW","title":"Term"}`, path: "models/Term.md",
		contains: "id: NEW\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n",
	}, {
		name: "card_model_create writes the templates", tool: "card_model_create",
		arguments: `{"title":"Term","fields":["Word","Meaning"],"templates":[{"name":"Recall","front":"{{Word}}","back":"{{Meaning}}"}]}`,
		answer:    `{"path":"Term.md","id":"NEW","title":"Term"}`, path: "Term.md",
		contains: "## Recall\n\n### Front\n\n{{Word}}\n\n### Back\n\n{{Meaning}}\n",
	}, {
		name: "card_model_edit writes the fields", tool: "card_model_edit",
		arguments: `{"path":"Animal.md","fields":["Name","Weight"],"fingerprint":"HASH",
			"templates":[{"name":"Recognize","front":"{{Name}}","back":"{{Weight}}"}]}`,
		answer: `{"path":"Animal.md","fingerprint":"HASH","total":0}`, path: "Animal.md",
		contains: "fields:\n  - Name\n  - Weight\nid: ", lacks: "Height",
	}, {
		name: "card_model_edit writes the templates", tool: "card_model_edit",
		arguments: `{"path":"Animal.md","fields":["Name"],"templates":[{"name":"Recall","front":"{{Name}}","back":"An animal"}],"fingerprint":"HASH"}`,
		answer:    `{"path":"Animal.md","fingerprint":"HASH","total":0}`, path: "Animal.md",
		contains: "## Recall\n\n### Front\n\n{{Name}}\n\n### Back\n\nAn animal\n", lacks: "Recognize",
	}, {
		name: "card_field_rename returns the decks it wrote and the decks it could not write", tool: "card_field_rename",
		arguments: `{"path":"Animal.md","from":"Height","to":"Shoulder height"}`, missing: "Flock.md",
		answer: `{"updatedDecks":["Herd.md"],"updatedHeadings":1,"failedDecks":["Flock.md"]}`, path: "Herd.md",
		contains: "### Shoulder height\n\nabout 45\"\n\n" + alpacaCard, lacks: "### Height",
	}}
}

func TestEachToolReturnsItsWholeAnswer(t *testing.T) {
	cases := slices.Concat(getReadCases(), getDeckEditCases(), getCardModelEditCases())
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			notes := getHerds()
			s, v := newSession(t, notes)
			s.toolContext = c.context
			if c.missing != "" {
				if err := os.Remove(filepath.Join(v.Path, c.missing)); err != nil {
					t.Fatal(err)
				}
			}
			arguments := strings.ReplaceAll(c.arguments, "HASH", domain.HashContent([]byte(notes[c.path].Text)))

			got := call[map[string]any](t, s, c.tool, json.RawMessage(arguments))

			var content string
			if c.path != "" {
				content = readVaultFile(t, v, c.path)
			}
			want := decodeAnswer(t, strings.ReplaceAll(c.answer, "HASH", domain.HashContent([]byte(content))))
			contains := c.contains
			for _, key := range []string{"id", "cardId"} {
				if want[key] != "NEW" {
					continue
				}
				created, isText := got[key].(string)
				if !isText || created == "" {
					t.Fatalf("%s returned no %s: %v", c.tool, key, got)
				}
				want[key], contains = created, strings.ReplaceAll(contains, "NEW", created)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s returned %v, want %v", c.tool, got, want)
			}
			if !strings.Contains(content, contains) {
				t.Errorf("%s contains %q, want the text %q", c.path, content, contains)
			}
			if c.lacks != "" && strings.Contains(content, c.lacks) {
				t.Errorf("%s contains %q, want no text %q", c.path, content, c.lacks)
			}
		})
	}
}

func decodeAnswer(t *testing.T, raw string) map[string]any {
	t.Helper()
	var answer map[string]any
	if err := json.Unmarshal([]byte(raw), &answer); err != nil {
		t.Fatalf("%v in %s", err, raw)
	}
	return answer
}

func readVaultFile(t *testing.T, v domain.Vault, path string) string {
	t.Helper()
	return onDisk(t, v.Path, path)
}
