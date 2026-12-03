package cards_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/edit"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
)

func newEditCardModel(vs vaulted) cards.EditCardModel {
	return cards.NewEditCardModel(
		cards.NewRead(vs.ports.Readers, vs.queries),
		cards.NewWrite(vs.ports.Readers, vs.ports.Writers, vs.queries, indexNothing,
			vaulttest.NewClock(), machineclock.Entropy{}))
}

func TestEditingACardModelWritesItsTemplatesAndFields(t *testing.T) {
	vs := newVaults(t)

	got, err := newEditCardModel(vs).Execute(t.Context(), vs.first, "Animal.md",
		[]format.CardTemplate{{Name: "Recognize", Front: "{{Wingspan}}", Back: "{{Name}}"}},
		[]string{"Name", "Wingspan"}, domain.FileStat{})
	if err != nil {
		t.Fatalf("edit: %v", err)
	}

	if !got.IsEdited() || got.FileStat.Size == 0 {
		t.Fatalf("result = %+v, want the card model edited", got)
	}
	target := read(t, vs.first, "Animal.md")
	if !strings.Contains(target, "{{Wingspan}}") || !strings.Contains(target, "  - Wingspan\n") {
		t.Errorf("the card model is %q, want the new template and field", target)
	}
	if !strings.Contains(target, "mine: keep me verbatim") {
		t.Errorf("a key nobody owns was rewritten: %q", target)
	}
}

func TestEditingANoteThatIsNotACardModelWritesNothing(t *testing.T) {
	vs := newVaults(t)
	before := read(t, vs.first, "decks/Birds.md")

	got, err := newEditCardModel(vs).Execute(t.Context(), vs.first, "decks/Birds.md",
		nil, []string{"Name"}, domain.FileStat{})
	if err != nil {
		t.Fatalf("edit: %v", err)
	}

	if got.IsEdited() || got.Outcome != edit.Ok || got.Type != format.TypeDeck {
		t.Errorf("result = %+v, want a deck reported", got)
	}
	if read(t, vs.first, "decks/Birds.md") != before {
		t.Error("the deck was written")
	}
}

func TestEditingAMissingCardModelReportsItMissing(t *testing.T) {
	vs := newVaults(t)

	got, err := newEditCardModel(vs).Execute(t.Context(), vs.first, "Nothing.md",
		nil, []string{"Name"}, domain.FileStat{})
	if err != nil {
		t.Fatalf("edit: %v", err)
	}

	if got.IsEdited() || got.Outcome != edit.Missing {
		t.Errorf("result = %+v, want the card model missing", got)
	}
}
