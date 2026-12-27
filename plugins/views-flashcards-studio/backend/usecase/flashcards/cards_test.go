package flashcards_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// A vault the index has never read is not a vault holding no cards. The
func TestAVaultTheIndexHasNotReadIsNotAVaultOfNoCards(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	unread := domain.Vault{ID: "nobody-scanned-this", Name: "Unread", Path: s.vault.Path}

	_, err := s.standings.Execute(t.Context(), unread)
	if !errors.Is(err, flashcards.ErrNotCarried) {
		t.Errorf("a vault the index has not read came back with %v", err)
	}
}

// A deck that cannot be read does not remove the cards of the other decks.
// The read failure is reported in the editor.
func TestADeckThatCannotBeReadPreservesTheOthersActive(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())

	whole, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(whole) == 0 {
		t.Fatal("the vault stands for nothing")
	}

	// The index still lists the deck; the file behind it is gone, which is what
	if err := os.Remove(filepath.Join(s.vault.Path, "decks", "Words.md")); err != nil {
		t.Fatal(err)
	}

	remaining, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatalf("one deck gone failed the whole vault: %v", err)
	}
	if len(remaining) == 0 {
		t.Error("one deck gone left the vault standing for nothing")
	}
	if len(remaining) >= len(whole) {
		t.Errorf("the gone deck still stands: %d review cards of %d", len(remaining), len(whole))
	}
	for _, one := range remaining {
		if one.Deck == "decks/Words.md" {
			t.Errorf("a card of the gone deck stands: %+v", one)
		}
	}
}

// readTally returns the vault's readers and counts how many times each file is
// read.
type readTally struct {
	inner ports.VaultReaders
	mu    sync.Mutex
	reads map[string]int
}

func (c *readTally) Open(v domain.Vault) (ports.VaultReader, error) {
	one, err := c.inner.Open(v)
	if err != nil {
		return nil, err
	}
	return deckReadCounter{VaultReader: one, of: c}, nil
}

func (c *readTally) take() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.reads
	c.reads = nil
	return out
}

type deckReadCounter struct {
	ports.VaultReader
	of *readTally
}

func (r deckReadCounter) Read(ctx context.Context, path string) ([]byte, error) {
	r.of.mu.Lock()
	if r.of.reads == nil {
		r.of.reads = make(map[string]int)
	}
	r.of.reads[path]++
	r.of.mu.Unlock()
	return r.VaultReader.Read(ctx, path)
}

func openTalliedVault(t *testing.T, notes vaulttest.Notes) (vaulted, flashcards.ListReviewCards, *readTally) {
	t.Helper()
	s := openVault(t, notes)
	reads := &readTally{inner: s.env.Ports.Readers}
	reviewCards := flashcards.NewListReviewCards(reads, s.notes, cards.NewRead(reads, s.links))
	reviewCards.Cores = 4
	if _, err := reviewCards.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	reads.take()
	return s, reviewCards, reads
}

func ids(reviewCards []flashcards.ReviewCard) []string {
	out := make([]string, 0, len(reviewCards))
	for _, f := range reviewCards {
		out = append(out, f.Deck+"|"+f.ID.Card+"|"+f.ID.Template)
	}
	return out
}

func listCards(t *testing.T, s vaulted, reviewCards flashcards.ListReviewCards) []string {
	t.Helper()
	found, err := reviewCards.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	return ids(found)
}

func TestASecondRequestDoesNotReadADeckThatHasNotChanged(t *testing.T) {
	t.Parallel()
	s, reviewCards, reads := openTalliedVault(t, getVault())

	again, err := reviewCards.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got := reads.take(); len(got) != 0 {
		t.Errorf("an unchanged vault was read again: %v", got)
	}
	if len(again) != 5 {
		t.Errorf("the second request stands for %d review cards, want 5", len(again))
	}
	for _, one := range again {
		front, _ := one.Lay()
		if front == "" {
			t.Errorf("a cached review card lays out nothing: %+v", one.ID)
		}
	}
}

func TestADeckWhoseSizeChangedIsReadAgain(t *testing.T) {
	t.Parallel()
	s, reviewCards, reads := openTalliedVault(t, getVault())

	write(t, s, "decks/Words.md", vaulttest.NewDeck(getVault()["decks/Words.md"].Text+"\n"))
	if _, err := reviewCards.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	got := reads.take()
	if got["decks/Words.md"] != 1 {
		t.Errorf("the changed deck was read %d times: %v", got["decks/Words.md"], got)
	}
	if got["decks/Mammals.md"] != 0 {
		t.Errorf("the unchanged deck was read: %v", got)
	}
}

func TestADeckWhoseModificationTimeChangedIsReadAgain(t *testing.T) {
	t.Parallel()
	s, reviewCards, reads := openTalliedVault(t, getVault())

	pos := filepath.Join(s.vault.Path, "decks", "Words.md")
	later := vaulttest.GetEpoch().Add(time.Hour)
	if err := os.Chtimes(pos, later, later); err != nil {
		t.Fatal(err)
	}
	if _, err := reviewCards.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	if got := reads.take(); got["decks/Words.md"] != 1 {
		t.Errorf("a deck touched in place was read %d times: %v", got["decks/Words.md"], got)
	}
}

func TestADeckThatIsDeletedPreservesNoEntryPrior(t *testing.T) {
	t.Parallel()
	s, reviewCards, reads := openTalliedVault(t, getVault())
	pos := filepath.Join(s.vault.Path, "decks", "Words.md")
	info, err := os.Stat(pos)
	if err != nil {
		t.Fatal(err)
	}

	remove(t, s, "decks/Words.md")
	remaining, err := reviewCards.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range remaining {
		if one.Deck == "decks/Words.md" {
			t.Fatalf("a deleted deck stands: %+v", one.ID)
		}
	}
	reads.take()

	// The same bytes under the same stamp are the file the entry was made from.
	write(t, s, "decks/Words.md", getVault()["decks/Words.md"])
	if err := os.Chtimes(pos, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	back, err := reviewCards.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got := reads.take(); got["decks/Words.md"] != 1 {
		t.Errorf("a deck that came back was read %d times: %v", got["decks/Words.md"], got)
	}
	if len(back) != 5 {
		t.Errorf("the vault stands for %d review cards, want 5", len(back))
	}
}

func TestAChangedCardModelIsReadAgainWithEveryDeckSplitByIt(t *testing.T) {
	t.Parallel()
	s, reviewCards, reads := openTalliedVault(t, getVault())

	write(t, s, "Animal.md", vaulttest.NewCardModel("Animal", getVault()["Animal.md"].Text+"\n"))
	if _, err := reviewCards.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	got := reads.take()
	if got["decks/Mammals.md"] != 1 {
		t.Errorf("the deck cut by the changed card model was read %d times: %v", got["decks/Mammals.md"], got)
	}
	if got["decks/Words.md"] != 0 {
		t.Errorf("a deck cut by another card model was read: %v", got)
	}
}

func TestInvalidatingACardModelForgetsEveryDeckSplitByIt(t *testing.T) {
	t.Parallel()
	s, reviewCards, reads := openTalliedVault(t, getVault())

	reviewCards.Invalidate(s.vault.ID, "Animal.md")
	if _, err := reviewCards.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	got := reads.take()
	if got["decks/Mammals.md"] != 1 || got["decks/Words.md"] != 0 {
		t.Errorf("reads after forgetting a card model: %v", got)
	}
}

func TestInvalidatingADeckForgetsIt(t *testing.T) {
	t.Parallel()
	s, reviewCards, reads := openTalliedVault(t, getVault())

	reviewCards.Invalidate(s.vault.ID, "decks/Words.md")
	if _, err := reviewCards.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	got := reads.take()
	if got["decks/Words.md"] != 1 || got["decks/Mammals.md"] != 0 {
		t.Errorf("reads after forgetting a deck: %v", got)
	}
}

func TestInvalidatingAllForgetsEveryDeck(t *testing.T) {
	t.Parallel()
	s, reviewCards, reads := openTalliedVault(t, getVault())

	reviewCards.InvalidateAll()
	if _, err := reviewCards.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	got := reads.take()
	if got["decks/Words.md"] != 1 || got["decks/Mammals.md"] != 1 {
		t.Errorf("reads after forgetting everything: %v", got)
	}
}

func TestAMarkSavedThroughTheAppIsActiveInTheNextRequest(t *testing.T) {
	t.Parallel()
	notes := vaulttest.Notes{
		"Term.md": getVault()["Term.md"],
		"decks/Words.md": vaulttest.NewDeck("---\ntype: deck\n---\n" +
			"\n## Leaf mold\n\n[[Term]]\n\n### Word\n\nLeaf mold\n\n### Meaning\n\nCompost\n"),
	}
	s := openVault(t, notes)
	reviewCards := flashcards.NewListReviewCards(s.env.Ports.Readers, s.notes, cards.NewRead(s.env.Ports.Readers, s.links))
	assigning := s.newAssignCardIDs(func(ctx context.Context, v domain.Vault, paths []string) error {
		reviewCards.Invalidate(v.ID, paths...)
		return s.scan(ctx, v, paths)
	})

	before, err := reviewCards.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 0 {
		t.Fatalf("a card with no card id stands: %v", ids(before))
	}
	if _, err := assigning.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	after, err := reviewCards.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 1 {
		t.Errorf("the marked card stands as %d review cards, want 1", len(after))
	}
}

func TestTheCardsAreReturnedInTheOrderOfThePathsWhateverParsesFirst(t *testing.T) {
	t.Parallel()
	notes := vaulttest.Notes{"Term.md": getVault()["Term.md"]}
	var paths []string
	for i := range 24 {
		path := fmt.Sprintf("decks/Deck%02d.md", i)
		paths = append(paths, path)
		notes[path] = vaulttest.NewDeck(fmt.Sprintf(
			"---\ntype: deck\n---\n\n## Card ^q%02dwxyzpqr\n\n[[Term]]\n\n### Word\n\nw%d\n\n### Meaning\n\nm%d\n", i, i, i))
	}
	s := openVault(t, notes)

	one := flashcards.NewListReviewCards(s.env.Ports.Readers, s.notes, cards.NewRead(s.env.Ports.Readers, s.links))
	want := listCards(t, s, one)
	if len(want) != len(paths) {
		t.Fatalf("%d decks stand as %d review cards", len(paths), len(want))
	}

	for range 10 {
		many := flashcards.NewListReviewCards(s.env.Ports.Readers, s.notes, cards.NewRead(s.env.Ports.Readers, s.links))
		many.Cores = 64
		if got := listCards(t, s, many); !reflect.DeepEqual(got, want) {
			t.Fatalf("the order moved:\n got %v\nwant %v", got, want)
		}
	}
}

func TestRequestsAndInvalidationsMakeNoRaceBetweenThem(t *testing.T) {
	t.Parallel()
	s, reviewCards, _ := openTalliedVault(t, getVault())

	var running sync.WaitGroup
	for range 8 {
		running.Add(2)
		go func() {
			defer running.Done()
			for range 20 {
				got, err := reviewCards.Execute(t.Context(), s.vault)
				if err != nil || len(got) != 5 {
					t.Errorf("a request came back with %d review cards and %v", len(got), err)
					return
				}
			}
		}()
		go func() {
			defer running.Done()
			for range 20 {
				reviewCards.Invalidate(s.vault.ID, "Term.md")
				reviewCards.InvalidateAll()
			}
		}()
	}
	running.Wait()
}

func TestAPoolOfOneAndAPoolOfManyGiveTheSameCardsEveryTime(t *testing.T) {
	t.Parallel()
	notes := vaulttest.Notes{"Term.md": getVault()["Term.md"]}
	for i := range 16 {
		path := fmt.Sprintf("decks/Deck%02d.md", i)
		notes[path] = vaulttest.NewDeck(fmt.Sprintf(
			"---\ntype: deck\n---\n\n## Card ^q%02dwxyzpqr\n\n[[Term]]\n\n### Word\n\nw%d\n\n### Meaning\n\nm%d\n", i, i, i))
	}
	s := openVault(t, notes)
	one := flashcards.NewListReviewCards(s.env.Ports.Readers, s.notes, cards.NewRead(s.env.Ports.Readers, s.links))
	one.Cores = 1
	want := listCards(t, s, one)

	for _, cores := range []int{2, 3, 16, 64} {
		many := flashcards.NewListReviewCards(s.env.Ports.Readers, s.notes, cards.NewRead(s.env.Ports.Readers, s.links))
		many.Cores = cores
		for range 3 {
			if got := listCards(t, s, many); !reflect.DeepEqual(got, want) {
				t.Fatalf("a pool of %d gave another order:\n got %v\nwant %v", cores, got, want)
			}
		}
	}
}

func TestADeckPastTheCardBoundIsParsedAgainWhileTheOthersStay(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	reads := &readTally{inner: s.env.Ports.Readers}
	reviewCards := flashcards.NewListReviewCards(reads, s.notes, cards.NewRead(reads, s.links))
	// Mammals yields four review cards and Words yields one.
	reviewCards.MaxCards = 3
	for range 2 {
		if _, err := reviewCards.Execute(t.Context(), s.vault); err != nil {
			t.Fatal(err)
		}
	}
	got := reads.take()
	if got["decks/Mammals.md"] != 2 || got["decks/Words.md"] != 1 {
		t.Errorf("reads under a bound of three review cards: %v", got)
	}
}

func getScheduledVault() vaulttest.Notes {
	return vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", "---\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n"+
			"\n## Say it\n\n### Front\n\n{{Word}}\n\n### Back\n\n{{Meaning}}\n"),
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 20\n"+
			"new_a_day: 8\nreviews_a_day: 45\nload: {sat: 50}\n---\n\n# Sanskrit\n"),
		"decks/Roots.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n"+
			"  - to: Sanskrit\n    role: ref\n    type: preset\n---\n"+
			"\n## Root ^k7m2xq9fzp\n\n[[Term]]\n\n### Word\n\nbhu\n\n### Meaning\n\nto be\n", vaulttest.NewPresetLink("Sanskrit", "Sanskrit.md")),
		"decks/Mantras.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n"+
			"  - to: Sanskrit\n    role: ref\n    type: preset\n---\n"+
			"\n## Gayatri ^zpqrstvwxy\n\n[[Term]]\n\n### Word\n\ngayatri\n\n### Meaning\n\na meter\n", vaulttest.NewPresetLink("Sanskrit", "Sanskrit.md")),
		"decks/Terms.md": vaulttest.NewDeck("---\ntype: deck\n---\n" +
			"\n## Term ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nsutra\n\n### Meaning\n\na thread\n"),
	}
}

func getSaturday() time.Time {
	return time.Date(2026, 9, 5, 10, 0, 0, 0, time.Local)
}
