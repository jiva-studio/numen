package service_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/service"
)

// cardsFixture is a vault with the notes given in it, and a client asking about its
// decks and its card models the way the window does.
type cardsFixture struct {
	models api.CardModelsAPI
	decks  api.DecksAPI
	root   string
}

func newCardsFixture(t *testing.T, notes vaulttest.Notes) *cardsFixture {
	t.Helper()

	env := vaulttest.New(t, notes)
	backend := service.New(service.Config{GetVault: vaulttest.NewVaults(env.Host), Store: vaulttest.NewFolders(env.Host), Now: vaulttest.NewClock()})

	return &cardsFixture{
		models: backend.Handlers().Models,
		decks:  backend.Handlers().Decks,
		root:   env.Vault.Path,
	}
}

func onDisk(t *testing.T, root, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

const animal = "---\ntype: card-model\nfields:\n  - Name\n  - Height\n---\n\n" +
	"## Recognize\n\n### Front\n\n{{Name}}\n\n### Back\n\n{{Height}}\n"

// threeCards is a deck whose second card has no wikilink, so it names no card model.
const threeCards = "---\ntype: deck\n---\n\n" +
	"## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n\nabout 45\"\n\n" +
	"## Alpaca ^3n8vr4tqch\n\nsomebody's prose\n\n### Name\n\nAlpaca\n\n### Height\n\nabout 36\"\n\n" +
	"## Vicuña ^9wq2xr4t8h\n\n[[Animal]]\n\n### Name\n\nVicuña\n\n### Height\n\nabout 34\"\n"

// dividedRun is the body of a deck of two sections: a card before the first one, a card model named
// by its path and by an alias, and text of the user under a heading and under a wikilink.
const dividedRun = "what a person wrote about their own deck\n\n" +
	"## Guanaco ^p4r7t2wxk9\n\nsomebody's prose\n\n### Name\n\nGuanaco\n\n" +
	"# Camelids\n\n" +
	"## Llama ^k7m2xq9fzp\n\n[[cards/Animal]]\n\n### Name\n\nLlama\n\n### Height\n\nabout 45\"\n\n" +
	"# Others\n\nwhat a person wrote about this section\n\n" +
	"## Vicuña ^9wq2xr4t8h\n\n[[Animal|животное]]\n\n### Name\n\nVicuña\n\n### Height\n\nabout 34\"\n"

func getAnimals() vaulttest.Notes {
	return vaulttest.Notes{
		"cards/Animal.md": vaulttest.NewCardModel("Animal", animal, "cards/Animal", "Animal|животное"),
		"cards/Place.md":  vaulttest.NewCardModel("Place", "---\ntype: card-model\nfields:\n  - Place\n---\n\n## Recall\n\n### Front\n\n{{Place}}\n\n### Back\n\nA place\n"),
		"Animals.md":      vaulttest.NewDeck("---\ntype: deck\n---\n\n" + dividedRun),
	}
}

const (
	deckCopy      = "Animals (conflict 2026-03-02).md"
	cardModelCopy = "cards/Animal (conflict 2026-03-02).md"
)

func writeElsewhere(t *testing.T, f *cardsFixture, path, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.root, filepath.FromSlash(path)), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func checkNoCopy(t *testing.T, f *cardsFixture, path string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(f.root, filepath.FromSlash(path))); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the vault has %s, want no conflict copy: %v", path, err)
	}
}

func TestWriteDeck_KeepsTheVersionWrittenElsewhereInACopy(t *testing.T) {
	f := newCardsFixture(t, getAnimals())
	read := readDeck(t, f, "Animals.md")
	other := "---\ntype: deck\n---\n\n## Yak ^k7m2xq9fzp\n\n[[cards/Animal]]\n\n### Name\n\nYak\n"
	writeElsewhere(t, f, "Animals.md", other)

	answer, err := f.decks.WriteDeck(t.Context(), &api.WriteDeckRequest{
		Path: "Animals.md", Preamble: "my own words", Sections: read.Deck.Sections, Cards: read.Deck.Cards, Tail: read.Deck.Tail,
		Baseline: read.At,
	})

	if err != nil || answer.Error != api.ErrorCodeUnspecified {
		t.Fatalf("writing the deck answered %+v, %v", answer, err)
	}
	if content := onDisk(t, f.root, "Animals.md"); !strings.Contains(content, "my own words") || !strings.Contains(content, "Guanaco") {
		t.Errorf("the deck contains %q, want the text that was written", content)
	}
	if content := onDisk(t, f.root, deckCopy); content != other {
		t.Errorf("the copy contains %q, want %q", content, other)
	}
	if after := readDeck(t, f, "Animals.md").At; *answer.At != *after {
		t.Errorf("the answer names the version %+v, and the file has %+v", answer.At, after)
	}
}

func TestWriteCardModel_KeepsTheVersionWrittenElsewhereInACopy(t *testing.T) {
	f := newCardsFixture(t, getAnimals())
	read := readCardModel(t, f, "cards/Animal.md")
	other := strings.Replace(animal, "  - Height\n", "  - Height\n  - Life span\n", 1)
	writeElsewhere(t, f, "cards/Animal.md", other)

	answer, err := f.models.WriteCardModel(t.Context(), &api.WriteCardModelRequest{
		Path: "cards/Animal.md", Fields: []string{"Name", "Height", "Weight"}, Templates: read.CardModel.Templates,
		Preamble: read.CardModel.Preamble, Tail: read.CardModel.Tail, Baseline: read.At,
	})

	if err != nil || answer.Error != api.ErrorCodeUnspecified {
		t.Fatalf("writing the card model answered %+v, %v", answer, err)
	}
	after := readCardModel(t, f, "cards/Animal.md")
	if got := after.CardModel.Fields; len(got) != 3 || got[2] != "Weight" {
		t.Errorf("the card model has the fields %q, want the ones that were written", got)
	}
	if content := onDisk(t, f.root, cardModelCopy); content != other {
		t.Errorf("the copy contains %q, want %q", content, other)
	}
	if *answer.At != *after.At {
		t.Errorf("the answer names the version %+v, and the file has %+v", answer.At, after.At)
	}
}

func TestWriteDeck_MakesNoCopyOfADeckOnlyThePresetOfChanged(t *testing.T) {
	f := newCardsFixture(t, getAnimals())
	read := readDeck(t, f, "Animals.md")
	writeElsewhere(t, f, "Animals.md", "---\ntype: deck\nlinks:\n  - type: preset\n    to: Sanskrit\n---\n\n"+dividedRun)

	answer, err := f.decks.WriteDeck(t.Context(), &api.WriteDeckRequest{
		Path: "Animals.md", Preamble: "my own words", Sections: read.Deck.Sections, Cards: read.Deck.Cards, Tail: read.Deck.Tail,
		Baseline: read.At,
	})

	if err != nil || answer.Error != api.ErrorCodeUnspecified {
		t.Fatalf("writing the deck answered %+v, %v", answer, err)
	}
	if content := onDisk(t, f.root, "Animals.md"); !strings.Contains(content, "to: Sanskrit") || !strings.Contains(content, "my own words") {
		t.Errorf("the deck contains %q, want the preset and the text that was written", content)
	}
	checkNoCopy(t, f, deckCopy)
}

func readDeck(t *testing.T, f *cardsFixture, path string) *api.ReadDeckResponse {
	t.Helper()
	answer, err := f.decks.ReadDeck(t.Context(), &api.ReadDeckRequest{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func readCardModel(t *testing.T, f *cardsFixture, path string) *api.ReadCardModelResponse {
	t.Helper()
	answer, err := f.models.ReadCardModel(t.Context(), &api.ReadCardModelRequest{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func TestReadDeck_ReturnsTheCardsWithTheirSectionsAndCardModels(t *testing.T) {
	f := newCardsFixture(t, getAnimals())

	read := readDeck(t, f, "Animals.md").Deck

	sections := read.Sections
	if len(sections) != 2 || sections[0].Name != "Camelids" || sections[1].Name != "Others" ||
		sections[1].Preamble != "what a person wrote about this section" {
		t.Errorf("the sections are %+v", sections)
	}
	if len(read.Cards) != 3 {
		t.Fatalf("the deck has %d cards, want 3", len(read.Cards))
	}
	lead, llama, vicuna := read.Cards[0], read.Cards[1], read.Cards[2]
	if lead.CardID != "p4r7t2wxk9" || lead.SectionIndex != nil || lead.CardModelPath != "" {
		t.Errorf("the card before the first section is %+v", lead)
	}
	if llama.CardID != "k7m2xq9fzp" || llama.SectionIndex == nil || *llama.SectionIndex != 0 ||
		llama.CardModelLink != "cards/Animal" || llama.CardModelPath != "cards/Animal.md" {
		t.Errorf("the card of the first section is %+v", llama)
	}
	if vicuna.CardID != "9wq2xr4t8h" || vicuna.SectionIndex == nil || *vicuna.SectionIndex != 1 ||
		vicuna.CardModelPath != "cards/Animal.md" {
		t.Errorf("the card of the second section is %+v", vicuna)
	}
	problems := read.Problems
	if len(problems) != 1 || problems[0].Kind != api.ProblemKindCardWithoutACardModel || problems[0].Card == nil || *problems[0].Card != 0 {
		t.Errorf("the problems are %+v, want the first card without a card model", problems)
	}
}

func TestWriteDeck_RoundTripPreservesCards(t *testing.T) {
	f := newCardsFixture(t, getAnimals())
	read := readDeck(t, f, "Animals.md")

	answer, err := f.decks.WriteDeck(t.Context(), &api.WriteDeckRequest{
		Path:     "Animals.md",
		Preamble: read.Deck.Preamble,
		Sections: read.Deck.Sections,
		Cards:    read.Deck.Cards,
		Tail:     read.Deck.Tail,
		Baseline: read.At,
	})

	if err != nil || answer.Error != api.ErrorCodeUnspecified {
		t.Fatalf("writing the deck back answered %+v, %v", answer, err)
	}
	if content := onDisk(t, f.root, "Animals.md"); !strings.HasSuffix(content, dividedRun) {
		t.Errorf("the deck contains %q", content)
	}
}

func TestCreateDeck_CreatesADeckInTheFolder(t *testing.T) {
	f := newCardsFixture(t, nil)

	answer, err := f.decks.CreateDeck(t.Context(), &api.CreateDeckRequest{Title: "Camelids", Path: "decks"})

	if err != nil || answer.Error != api.ErrorCodeUnspecified || answer.Path != "decks/Camelids.md" {
		t.Fatalf("creating the deck answered %+v, %v", answer, err)
	}
	if read := readDeck(t, f, answer.Path); read.Error != api.ErrorCodeUnspecified || len(read.Deck.Cards) != 0 {
		t.Errorf("the created deck reads as %+v", read)
	}
}

func TestListCardModels_LimitedListReturnsTotal(t *testing.T) {
	f := newCardsFixture(t, getAnimals())

	answer, err := f.models.ListCardModels(t.Context(), &api.ListCardModelsRequest{Limit: 1})

	if err != nil || answer.Total != 2 || len(answer.CardModels) != 1 {
		t.Fatalf("listing the card models answered %+v, %v", answer, err)
	}
	if one := answer.CardModels[0]; one.Path != "cards/Animal.md" || len(one.Fields) != 2 || one.Fields[0] != "Name" {
		t.Errorf("the first card model is %+v", one)
	}
}

func TestCreateCardModel_CreatesACardModelWithTheFields(t *testing.T) {
	f := newCardsFixture(t, nil)

	answer, err := f.models.CreateCardModel(t.Context(), &api.CreateCardModelRequest{
		Title: "Bird", Path: "cards", Fields: []string{"Species", "Wingspan"},
	})

	if err != nil || answer.Error != api.ErrorCodeUnspecified || answer.Path != "cards/Bird.md" {
		t.Fatalf("creating the card model answered %+v, %v", answer, err)
	}
	read := readCardModel(t, f, answer.Path)
	if read.Error != api.ErrorCodeUnspecified || len(read.CardModel.Fields) != 2 || read.CardModel.Fields[0] != "Species" {
		t.Errorf("the created card model reads as %+v", read)
	}
}

func TestWriteCardModel_WritesTheTemplatesAndTheFields(t *testing.T) {
	f := newCardsFixture(t, getAnimals())
	read := readCardModel(t, f, "cards/Animal.md")
	templates := read.CardModel.Templates
	templates[0].Back = "{{Height}} at the shoulder"

	answer, err := f.models.WriteCardModel(t.Context(), &api.WriteCardModelRequest{
		Path:      "cards/Animal.md",
		Fields:    []string{"Name", "Height", "Life span"},
		Templates: templates,
		Preamble:  read.CardModel.Preamble,
		Tail:      read.CardModel.Tail,
		Baseline:  read.At,
	})

	if err != nil || answer.Error != api.ErrorCodeUnspecified {
		t.Fatalf("writing the card model answered %+v, %v", answer, err)
	}
	after := readCardModel(t, f, "cards/Animal.md")
	if got := after.CardModel.Templates; len(got) != 1 || got[0].Back != "{{Height}} at the shoulder" {
		t.Errorf("the templates are %+v", got)
	}
	if got := after.CardModel.Fields; len(got) != 3 || got[2] != "Life span" {
		t.Errorf("the fields are %v", got)
	}
	if answer.At.Hash != after.At.Hash {
		t.Errorf("the answer names the version %+v, and the file has %+v", answer.At, after.At)
	}
}

func TestRenameCardModelField_RenamesItInTheCardModelAndItsDecks(t *testing.T) {
	f := newCardsFixture(t, getAnimals())
	read := readCardModel(t, f, "cards/Animal.md")

	answer, err := f.models.RenameCardModelField(t.Context(), &api.RenameCardModelFieldRequest{
		Path: "cards/Animal.md", From: "Height", To: "Shoulder height", Baseline: read.At,
	})

	if err != nil || answer.Error != api.ErrorCodeUnspecified {
		t.Fatalf("renaming the field answered %+v, %v", answer, err)
	}
	if len(answer.Decks) != 1 || answer.Decks[0] != "Animals.md" || answer.Cards != 2 || len(answer.NotWritten) != 0 {
		t.Errorf("the rename wrote %v, %d cards, and not %+v", answer.Decks, answer.Cards, answer.NotWritten)
	}
	after := readCardModel(t, f, "cards/Animal.md")
	if got := after.CardModel; got.Fields[1] != "Shoulder height" || got.Templates[0].Back != "{{Shoulder height}}" || len(got.Problems) != 0 {
		t.Errorf("the card model reads as %+v", got)
	}
	if answer.At.Hash != after.At.Hash {
		t.Errorf("the answer names the version %+v, and the file has %+v", answer.At, after.At)
	}
	if content := onDisk(t, f.root, "Animals.md"); strings.Count(content, "### Shoulder height\n") != 2 {
		t.Errorf("the deck contains %q", content)
	}
}

// A failure of the note is an error code of the answer, and a failure of the request is an API error.
func TestCardMethodsReturnTheErrorOfTheCall(t *testing.T) {
	read := &api.FileStat{Size: 1, Mtime: 1, Hash: strings.Repeat("0", 64)}
	outside, nowhere := "../../etc/passwd", int32(99)
	for _, c := range []struct {
		name string
		call func(context.Context, *cardsFixture) (api.ErrorCode, error)
		want api.ErrorCode
		code server.ErrorCode
	}{
		{name: "reading a card model as a deck", want: api.ErrorCodeNotADeck, call: func(ctx context.Context, f *cardsFixture) (api.ErrorCode, error) {
			answer, err := f.decks.ReadDeck(ctx, &api.ReadDeckRequest{Path: "cards/Animal.md"})
			return answer.Error, err
		}},
		{name: "writing a deck that was removed since the read", want: api.ErrorCodeNotFound, call: func(ctx context.Context, f *cardsFixture) (api.ErrorCode, error) {
			answer, err := f.decks.WriteDeck(ctx, &api.WriteDeckRequest{Path: "Nowhere.md", Baseline: read})
			return answer.Error, err
		}},
		{name: "writing a card model that was removed since the read", want: api.ErrorCodeNotFound, call: func(ctx context.Context, f *cardsFixture) (api.ErrorCode, error) {
			answer, err := f.models.WriteCardModel(ctx, &api.WriteCardModelRequest{Path: "cards/Nowhere.md", Fields: []string{"Name"}, Baseline: read})
			return answer.Error, err
		}},
		{name: "creating a card model at a taken path", want: api.ErrorCodeAlreadyExists, call: func(ctx context.Context, f *cardsFixture) (api.ErrorCode, error) {
			answer, err := f.models.CreateCardModel(ctx, &api.CreateCardModelRequest{Title: "Animal", Path: "cards", Fields: []string{"Species"}})
			return answer.Error, err
		}},
		{name: "creating a deck at a taken path", want: api.ErrorCodeAlreadyExists, call: func(ctx context.Context, f *cardsFixture) (api.ErrorCode, error) {
			answer, err := f.decks.CreateDeck(ctx, &api.CreateDeckRequest{Title: "Animal", Path: "cards"})
			return answer.Error, err
		}},
		{name: "creating a deck in a folder that is a file", want: api.ErrorCodeAlreadyExists, call: func(ctx context.Context, f *cardsFixture) (api.ErrorCode, error) {
			answer, err := f.decks.CreateDeck(ctx, &api.CreateDeckRequest{Title: "Camelids", Path: "Animals.md"})
			return answer.Error, err
		}},
		{name: "writing a card into a section the deck does not have", code: server.CodeInvalidArgument, call: func(ctx context.Context, f *cardsFixture) (api.ErrorCode, error) {
			_, err := f.decks.WriteDeck(ctx, &api.WriteDeckRequest{Path: "Animals.md", Cards: []*api.Card{{Heading: "Llama", SectionIndex: &nowhere}}})
			return api.ErrorCodeUnspecified, err
		}},
		{name: "reading a deck outside the vault", code: server.CodeInvalidArgument, call: func(ctx context.Context, f *cardsFixture) (api.ErrorCode, error) {
			_, err := f.decks.ReadDeck(ctx, &api.ReadDeckRequest{Path: outside})
			return api.ErrorCodeUnspecified, err
		}},
		{name: "reading a card model outside the vault", code: server.CodeInvalidArgument, call: func(ctx context.Context, f *cardsFixture) (api.ErrorCode, error) {
			_, err := f.models.ReadCardModel(ctx, &api.ReadCardModelRequest{Path: outside})
			return api.ErrorCodeUnspecified, err
		}},
		{name: "creating a deck outside the vault", code: server.CodeInvalidArgument, call: func(ctx context.Context, f *cardsFixture) (api.ErrorCode, error) {
			_, err := f.decks.CreateDeck(ctx, &api.CreateDeckRequest{Title: "Elsewhere", Path: "../elsewhere"})
			return api.ErrorCodeUnspecified, err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			notes := getAnimals()
			f := newCardsFixture(t, notes)

			got, err := c.call(t.Context(), f)

			if got != c.want || codeOf(err) != c.code {
				t.Errorf("the call returned %q and %v, want %q and the code %q", got, err, c.want, c.code)
			}
			for path, content := range notes {
				if onDisk(t, f.root, path) != content.Text {
					t.Errorf("the call changed %s", path)
				}
			}
		})
	}
}

func codeOf(err error) server.ErrorCode {
	if failure, ok := errors.AsType[*server.APIError](err); ok {
		return failure.Code
	}
	return ""
}
