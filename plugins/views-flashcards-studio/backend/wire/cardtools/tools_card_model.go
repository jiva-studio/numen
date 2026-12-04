package cardtools

import (
	"context"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
)

// CardModelTools are the tools that make and change card models: they create a card model, edit its
// fields and templates in place, and rename one of its fields in every deck it cuts.
type CardModelTools struct {
	vaults      vaultSource
	create      cards.Create
	editModel   cards.EditCardModel
	renameField cards.RenameField
}

// NewCardModelTools looks up the vault of each call through getVault. The rename an agent runs is
// bounded, so renameField is built with cards.NewAgentRename.
func NewCardModelTools(
	getVault func(domain.VaultID) host.VaultSelector, create cards.Create, editModel cards.EditCardModel, renameField cards.RenameField,
) *CardModelTools {
	return &CardModelTools{vaults: getVault, create: create, editModel: editModel, renameField: renameField}
}

func (t *CardModelTools) listAdds() []func(*tools.Registry) error {
	return []func(*tools.Registry) error{t.addCardCardModelCreate, t.addCardCardModelEdit, t.addCardFieldRename}
}

type cardModelCreateInput struct {
	Title     string         `json:"title" jsonschema:"the title of the card model"`
	Fields    []string       `json:"fields" jsonschema:"the field names, in order; the heading of a card is taken from the first field"`
	Templates []CardTemplate `json:"templates" jsonschema:"the templates that render the cards of this card model"`
	Folder    string         `json:"folder,omitempty" jsonschema:"the folder to create it in, relative to the vault folder; the root by default"`
}

func (t *CardModelTools) addCardCardModelCreate(registry *tools.Registry) error {
	return tools.Add(registry, tools.Spec{
		Name:  "card_model_create",
		Title: "Create a card model",
		Description: "Create a card model: its field names in order, and the templates its " +
			"cards are rendered with. A template is HTML with `{{Field}}` placeholders, and " +
			"every name in braces must be one of the fields. The heading of a card is the first " +
			"line of its first field, so at least one field is required. The file is named after " +
			"the title, and that filename is the name used in a card's wikilink, which " +
			"`card_model_list` returns under `name`.",
		Effect: tools.ReadWrite,
	}, func(ctx context.Context, in cardModelCreateInput) (CreatedNote, error) {
		v, err := t.vaults.getVault(ctx)
		if err != nil {
			return CreatedNote{}, err
		}
		return newNoteCreated(t.create.CreateCardModel(ctx, v, cards.New{
			Title: in.Title, Body: "", Path: in.Folder, Fields: in.Fields, Templates: newCardTemplates(in.Templates),
		}))
	})
}

type fieldRenameInput struct {
	Path string `json:"path" jsonschema:"the path of the card model that declares the field"`
	From string `json:"from" jsonschema:"the current field name"`
	To   string `json:"to" jsonschema:"the new field name"`
}

type fieldRenameOutput struct {
	UpdatedDecks    []string `json:"updatedDecks,omitempty" jsonschema:"the decks in which a heading was rewritten"`
	UpdatedHeadings int      `json:"updatedHeadings" jsonschema:"the number of rewritten headings"`
	FailedDecks     []string `json:"failedDecks,omitempty" jsonschema:"the decks the rename could not be written to; they keep the old heading"`
}

func (t *CardModelTools) addCardFieldRename(registry *tools.Registry) error {
	return tools.Add(registry, tools.Spec{
		Name:  "card_field_rename",
		Title: "Rename a field",
		Description: "Rename a field of a card model everywhere it is written. A field name is " +
			"in the card model that declares it and is a heading in every card of that card " +
			"model in every deck, so renaming it in one place leaves values under a heading no " +
			"card model declares. This rewrites every heading and keeps the values under them. " +
			"Every field, the first included, is a heading in every card, so any rename updates " +
			"the decks. A deck that could not be written is returned under `failedDecks` and " +
			"keeps the old heading. Every deck of the vault is read, so the call fails for a " +
			"vault with more than " + fmt.Sprint(cards.MaxDecksPerRename) + " decks; rename the " +
			"field in the window then.",
		Effect: tools.ReadWrite,
	}, t.renameCardField)
}

func (t *CardModelTools) renameCardField(ctx context.Context, in fieldRenameInput) (fieldRenameOutput, error) {
	v, err := t.vaults.getVault(ctx)
	if err != nil {
		return fieldRenameOutput{}, err
	}
	renamed, err := t.renameField.Execute(ctx, v, cards.Rename{
		CardModel: in.Path, From: in.From, To: in.To, FileStat: domain.FileStat{Path: "", Kind: "", Size: 0, ModTime: time.Time{}},
	})
	if err != nil {
		return fieldRenameOutput{}, err
	}
	res := fieldRenameOutput{UpdatedDecks: renamed.Decks, UpdatedHeadings: renamed.Cards, FailedDecks: nil}
	for _, deck := range renamed.NotWritten {
		res.FailedDecks = append(res.FailedDecks, deck.Path)
	}
	return res, nil
}

type cardModelEditInput struct {
	Path        string         `json:"path" jsonschema:"the path of the card model to edit, relative to the vault folder"`
	Fields      []string       `json:"fields" jsonschema:"the field names, in order; the heading of a card is taken from the first field"`
	Templates   []CardTemplate `json:"templates" jsonschema:"the templates that render the cards of this card model"`
	Fingerprint string         `json:"fingerprint" jsonschema:"the card model fingerprint returned by card_model_read; a write against a changed card model is rejected"`
}

func (t *CardModelTools) addCardCardModelEdit(registry *tools.Registry) error {
	return tools.Add(registry, tools.Spec{
		Effect: tools.ReadWrite,
		Name:   "card_model_edit",
		Title:  "Edit a card model",
		Description: "Change the field names and templates of a card model in place. Pass the " +
			"fingerprint from `card_model_read`; a write against a changed card model is rejected.",
	}, t.writeCardCardModelEdit)
}

func (t *CardModelTools) writeCardCardModelEdit(ctx context.Context, in cardModelEditInput) (WriteOutcome, error) {
	fp, err := parseFingerprint(in.Fingerprint)
	if err != nil {
		return WriteOutcome{}, err
	}
	v, err := t.vaults.getVault(ctx)
	if err != nil {
		return WriteOutcome{}, err
	}
	edited, err := t.editModel.Execute(ctx, v, in.Path, newCardTemplates(in.Templates), in.Fields, fp)
	if err != nil {
		return WriteOutcome{}, err
	}
	if !edited.IsEdited() {
		return WriteOutcome{}, describeCardModelRead(in.Path, edited.Outcome)
	}
	return WriteOutcome{
		Path:        in.Path,
		Fingerprint: buildFingerprint(edited.FileStat),
		Total:       0,
		CardID:      "",
	}, nil
}
