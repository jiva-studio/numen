package cards_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/edit"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/note"
)

const (
	birds      = "decks/Birds.md"
	birdsCopy  = "decks/Birds (conflict 2026-03-02).md"
	animalFile = "Animal.md"
	animalCopy = "Animal (conflict 2026-03-02).md"

	wrenBody    = "\n## Wren ^3f4g5h6j7k\n\n[[Animal]]\n\n### Name\n\nWren\n\n### Height\n\nabout 5\"\n"
	robinDeck   = "---\ntype: deck\n---\n\n## Robin ^zpqrstvwxy\n\n[[Animal]]\n\n### Name\n\nRobin\n"
	animalBody  = "\n## Recognize\n\n### Front\n\n{{Name}}\n\n### Back\n\n{{Height}}\n"
	changedBody = "\n## Recognize\n\n### Front\n\n{{Height}}\n\n### Back\n\n{{Name}}\n"
)

func newSave(vs vaulted, writers ports.VaultWriters, index note.IndexUpdater) cards.Save {
	return cards.NewSave(cards.Config{
		Readers: vs.ports.Readers, Writers: writers, Links: vs.queries, Index: index,
		Now: vaulttest.NewClock(), Entropy: machineclock.Entropy{},
	})
}

func readDeckBaseline(t *testing.T, vs vaulted, path string) *edit.Baseline {
	t.Helper()
	got, err := cards.NewRead(vs.ports.Readers, vs.queries).ReadDeck(t.Context(), vs.first, path)
	if err != nil {
		t.Fatal(err)
	}
	return &edit.Baseline{Prose: got.TextHash, FileStat: got.FileStat}
}

func readCardModelBaseline(t *testing.T, vs vaulted, path string) *edit.Baseline {
	t.Helper()
	got, err := cards.NewRead(vs.ports.Readers, vs.queries).ReadCardModel(t.Context(), vs.first, path)
	if err != nil {
		t.Fatal(err)
	}
	return &edit.Baseline{Prose: got.TextHash, FileStat: got.FileStat}
}

func listCopies(t *testing.T, vs vaulted) []string {
	t.Helper()
	var copies []string
	for _, pattern := range []string{"*(conflict *", "decks/*(conflict *"} {
		found, err := filepath.Glob(filepath.Join(vs.first.Path, pattern))
		if err != nil {
			t.Fatal(err)
		}
		copies = append(copies, found...)
	}
	return copies
}

func TestSaveDeck_KeepsTheOtherVersionInACopy(t *testing.T) {
	vs := newVaults(t)
	baseline := readDeckBaseline(t, vs, birds)
	write(t, vs.first, birds, robinDeck)
	var indexed []string

	saved, err := newSave(vs, vs.ports.Writers, recordIndexed(&indexed)).SaveDeck(t.Context(), vs.first, birds, wrenBody, baseline)

	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if got := read(t, vs.first, birds); !strings.HasSuffix(got, wrenBody) {
		t.Errorf("the deck has %q, want the text that was saved", got)
	}
	if got := read(t, vs.first, birdsCopy); got != robinDeck {
		t.Errorf("the copy has %q, want %q", got, robinDeck)
	}
	if after := readDeckBaseline(t, vs, birds); saved.Prose != after.Prose || saved.FileStat.Hash != after.FileStat.Hash {
		t.Errorf("the save returned %+v, and the file is %+v", saved, after)
	}
	if !slices.Equal(indexed, []string{birds, birdsCopy}) {
		t.Errorf("the index was updated for %q", indexed)
	}
}

func TestSaveCardModel_KeepsTheOtherVersionInACopy(t *testing.T) {
	for name, other := range map[string]string{
		"other templates": "---\ntype: card-model\nfields:\n  - Name\n  - Height\n  - Life span\n---\n" + changedBody,
		"other fields":    "---\ntype: card-model\nfields:\n  - Name\n  - Wingspan\n---\n" + animalBody,
	} {
		t.Run(name, func(t *testing.T) {
			vs := newVaults(t)
			baseline := readCardModelBaseline(t, vs, animalFile)
			write(t, vs.first, animalFile, other)

			saved, err := newSave(vs, vs.ports.Writers, indexNothing).
				SaveCardModel(t.Context(), vs.first, animalFile, animalBody, []string{"Name", "Weight"}, baseline)

			if err != nil {
				t.Fatalf("save: %v", err)
			}
			if got := read(t, vs.first, animalFile); !strings.Contains(got, "  - Name\n  - Weight\n") || !strings.HasSuffix(got, "---\n"+animalBody) {
				t.Errorf("the card model has %q, want the text that was saved", got)
			}
			if got := read(t, vs.first, animalCopy); got != other {
				t.Errorf("the copy has %q, want %q", got, other)
			}
			if after := readCardModelBaseline(t, vs, animalFile); saved.Prose != after.Prose {
				t.Errorf("the save returned the text %q, and the file has %q", saved.Prose, after.Prose)
			}
		})
	}
}

func TestSave_MakesNoCopyOfTheTextBeingSaved(t *testing.T) {
	vs := newVaults(t)
	u := newSave(vs, vs.ports.Writers, indexNothing)
	deck, cardModel := readDeckBaseline(t, vs, birds), readCardModelBaseline(t, vs, animalFile)
	write(t, vs.first, birds, "---\ntype: deck\n---\n"+wrenBody)
	write(t, vs.first, animalFile, "---\ntype: card-model\nfields:\n  - Name\n  - Height\n---\n"+changedBody)

	if _, err := u.SaveDeck(t.Context(), vs.first, birds, wrenBody, deck); err != nil {
		t.Fatalf("save the deck: %v", err)
	}
	if _, err := u.SaveCardModel(
		t.Context(), vs.first, animalFile, changedBody, []string{"Name", "Height"}, cardModel); err != nil {
		t.Fatalf("save the card model: %v", err)
	}

	if copies := listCopies(t, vs); len(copies) != 0 {
		t.Errorf("the vault has the copies %q", copies)
	}
}

func TestSave_MakesNoCopyWhenOnlyTheOtherFrontmatterChanged(t *testing.T) {
	vs := newVaults(t)
	u := newSave(vs, vs.ports.Writers, indexNothing)
	deck, cardModel := readDeckBaseline(t, vs, birds), readCardModelBaseline(t, vs, animalFile)
	for _, path := range []string{birds, animalFile} {
		write(t, vs.first, path, strings.Replace(read(t, vs.first, path), "---\ntype:", "---\ntags: [new]\ntype:", 1))
	}

	if _, err := u.SaveDeck(t.Context(), vs.first, birds, wrenBody, deck); err != nil {
		t.Fatalf("save the deck: %v", err)
	}
	if _, err := u.SaveCardModel(
		t.Context(), vs.first, animalFile, changedBody, []string{"Name", "Height"}, cardModel); err != nil {
		t.Fatalf("save the card model: %v", err)
	}

	if copies := listCopies(t, vs); len(copies) != 0 {
		t.Errorf("the vault has the copies %q", copies)
	}
	for _, path := range []string{birds, animalFile} {
		if got := read(t, vs.first, path); !strings.Contains(got, "tags: [new]") {
			t.Errorf("%s lost the frontmatter written elsewhere: %q", path, got)
		}
	}
}

// changingWriters replaces the file with another version before the first writes of it, as a program outside does.
type changingWriters struct {
	ports.VaultWriters
	target   string
	versions []string
}

func (w *changingWriters) Open(v domain.Vault) (ports.VaultWriter, error) {
	writer, err := w.VaultWriters.Open(v)
	if err != nil {
		return nil, err
	}
	return changingWriter{VaultWriter: writer, on: w}, nil
}

type changingWriter struct {
	ports.VaultWriter
	on *changingWriters
}

func (w changingWriter) Write(
	ctx context.Context, path string, content []byte, stat domain.FileStat,
) (domain.FileStat, error) {
	if len(w.on.versions) > 0 {
		next := w.on.versions[0]
		w.on.versions = w.on.versions[1:]
		if err := os.WriteFile(w.on.target, []byte(next), 0o600); err != nil {
			return domain.FileStat{}, err
		}
	}
	return w.VaultWriter.Write(ctx, path, content, stat)
}

func createChangingWriters(vs vaulted, path string, versions ...string) *changingWriters {
	return &changingWriters{
		VaultWriters: vs.ports.Writers, target: filepath.Join(vs.first.Path, filepath.FromSlash(path)), versions: versions,
	}
}

func TestSave_CopiesAVersionThatAppearsDuringTheSave(t *testing.T) {
	otherModel := "---\ntype: card-model\nfields:\n  - Name\n  - Wingspan\n---\n" + animalBody
	for _, c := range []struct {
		name, path, copyPath, other string
		save                        func(t *testing.T, vs vaulted, u cards.Save) error
	}{
		{"a deck", birds, birdsCopy, robinDeck, func(t *testing.T, vs vaulted, u cards.Save) error {
			t.Helper()
			_, err := u.SaveDeck(t.Context(), vs.first, birds, wrenBody, readDeckBaseline(t, vs, birds))
			return err
		}},
		{"a card model", animalFile, animalCopy, otherModel, func(t *testing.T, vs vaulted, u cards.Save) error {
			t.Helper()
			_, err := u.SaveCardModel(t.Context(), vs.first, animalFile, changedBody, []string{"Name", "Height"},
				readCardModelBaseline(t, vs, animalFile))
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			vs := newVaults(t)

			if err := c.save(t, vs, newSave(vs, createChangingWriters(vs, c.path, c.other), indexNothing)); err != nil {
				t.Fatalf("save: %v", err)
			}

			if got := read(t, vs.first, c.copyPath); got != c.other {
				t.Errorf("the copy has %q, want %q", got, c.other)
			}
			if got := read(t, vs.first, c.path); got == c.other {
				t.Errorf("the file has the other version")
			}
			if copies := listCopies(t, vs); len(copies) != 1 {
				t.Errorf("the vault has the copies %q, want one", copies)
			}
		})
	}
}

func TestSaveDeck_ReportsAFileThatChangesAtEveryAttempt(t *testing.T) {
	vs := newVaults(t)
	baseline := readDeckBaseline(t, vs, birds)
	var versions []string
	for number := range 10 {
		versions = append(versions, robinDeck+strconv.Itoa(number)+"\n")
	}
	writers := createChangingWriters(vs, birds, versions...)

	_, err := newSave(vs, writers, indexNothing).SaveDeck(t.Context(), vs.first, birds, wrenBody, baseline)

	if !errors.Is(err, edit.ErrStale) {
		t.Errorf("save: %v, want %v", err, edit.ErrStale)
	}
	if got := read(t, vs.first, birds); !strings.HasPrefix(got, robinDeck) {
		t.Errorf("the deck has %q, want the version written elsewhere", got)
	}
}

func TestSave_DoesNotCreateAFileRemovedSinceTheBaseline(t *testing.T) {
	vs := newVaults(t)
	u := newSave(vs, vs.ports.Writers, indexNothing)
	deck, cardModel := readDeckBaseline(t, vs, birds), readCardModelBaseline(t, vs, animalFile)
	for _, path := range []string{birds, animalFile} {
		if err := os.Remove(filepath.Join(vs.first.Path, filepath.FromSlash(path))); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := u.SaveDeck(t.Context(), vs.first, birds, wrenBody, deck); !errors.Is(err, edit.ErrNoNote) {
		t.Errorf("save the deck: %v, want %v", err, edit.ErrNoNote)
	}
	if _, err := u.SaveCardModel(
		t.Context(), vs.first, animalFile, animalBody, []string{"Name"}, cardModel); !errors.Is(err, edit.ErrNoNote) {
		t.Errorf("save the card model: %v, want %v", err, edit.ErrNoNote)
	}

	for _, path := range []string{birds, animalFile} {
		if _, err := os.Stat(filepath.Join(vs.first.Path, filepath.FromSlash(path))); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s was created: %v", path, err)
		}
	}
}

func TestSave_CreatesAMissingFileWithoutABaseline(t *testing.T) {
	vs := newVaults(t)
	u := newSave(vs, vs.ports.Writers, indexNothing)
	reader := cards.NewRead(vs.ports.Readers, vs.queries)

	if _, err := u.SaveDeck(t.Context(), vs.first, "decks/Gone.md", wrenBody, nil); err != nil {
		t.Fatalf("save the deck: %v", err)
	}
	if _, err := u.SaveCardModel(t.Context(), vs.first, "Gone.md", animalBody, []string{"Name", "Height"}, nil); err != nil {
		t.Fatalf("save the card model: %v", err)
	}

	deck, err := reader.ReadDeck(t.Context(), vs.first, "decks/Gone.md")
	if err != nil || deck.Type != format.TypeDeck || len(deck.Body.Cards) != 1 {
		t.Errorf("the deck reads as %+v (%v)", deck, err)
	}
	cardModel, err := reader.ReadCardModel(t.Context(), vs.first, "Gone.md")
	if err != nil || cardModel.Type != format.TypeCardModel || !slices.Equal(cardModel.Body.Fields, []string{"Name", "Height"}) {
		t.Errorf("the card model reads as %+v (%v)", cardModel, err)
	}
	if got := read(t, vs.first, "decks/Gone.md"); !strings.HasPrefix(got, "---\nid: ") {
		t.Errorf("the deck has no identifier: %q", got)
	}
	if copies := listCopies(t, vs); len(copies) != 0 {
		t.Errorf("the vault has the copies %q", copies)
	}
}

func TestSaveDeck_KeepsAFileCreatedAgainElsewhereWithoutABaseline(t *testing.T) {
	vs := newVaults(t)

	if _, err := newSave(vs, vs.ports.Writers, indexNothing).SaveDeck(t.Context(), vs.first, birds, robinDeck[len("---\ntype: deck\n---\n"):], nil); err != nil {
		t.Fatalf("save: %v", err)
	}

	if got := read(t, vs.first, birdsCopy); got != getAnimals()[birds].Text {
		t.Errorf("the copy has %q, want the file that was there", got)
	}
}

func TestSave_RefusesABodyThatStartsFrontmatter(t *testing.T) {
	vs := newVaults(t)

	_, err := newSave(vs, vs.ports.Writers, indexNothing).
		SaveCardModel(t.Context(), vs.first, animalFile, "---\ntitle: no\n---\n", []string{"Name"}, nil)

	if !errors.Is(err, edit.ErrBodyUnwritable) {
		t.Errorf("save: %v, want %v", err, edit.ErrBodyUnwritable)
	}
}

func TestSave_RefusesATextOverTheLimit(t *testing.T) {
	vs := newVaults(t)
	u := newSave(vs, vs.ports.Writers, indexNothing)

	if _, err := u.SaveDeck(
		t.Context(), vs.first, birds, strings.Repeat("x", format.MaxDeckBytes+1), nil); !errors.Is(err, edit.ErrTooLarge) {
		t.Errorf("save the deck: %v, want %v", err, edit.ErrTooLarge)
	}
	if _, err := u.SaveCardModel(
		t.Context(), vs.first, animalFile, strings.Repeat("x", edit.MaxBytes+1), nil, nil); !errors.Is(err, edit.ErrTooLarge) {
		t.Errorf("save the card model: %v, want %v", err, edit.ErrTooLarge)
	}
}
