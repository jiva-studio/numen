package flashcards_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// A caller requests a fixed range of days. Both ends are inclusive, an empty
// end is unbounded at that end, and the streak and the count cover the whole
// vault either way.
func TestGetReviewDaysKeepsTheDaysInsideTheStretch(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	now := vaulttest.GetEpoch()
	yesterday, twoDaysAgo := now.AddDate(0, 0, -1), now.AddDate(0, 0, -2)
	for _, item := range []time.Time{twoDaysAgo, yesterday, now} {
		if _, err := s.run(t, item).Answer(t.Context(), on, review.Good, 0); err != nil {
			t.Fatal(err)
		}
	}
	older, middle, newest := getToday().GetName(twoDaysAgo), getToday().GetName(yesterday), getToday().GetName(now)
	get := flashcards.NewGetReviewDays(s.counted)

	for name, one := range map[string]struct {
		from, to string
		want     []string
	}{
		"both ends":   {middle, middle, []string{middle}},
		"from alone":  {middle, "", []string{middle, newest}},
		"to alone":    {"", middle, []string{older, middle}},
		"neither end": {"", "", []string{older, middle, newest}},
		"nothing in":  {"2000-01-01", "2000-12-31", nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := get.Execute(t.Context(), s.vault, one.from, one.to)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Days) != len(one.want) {
				t.Fatalf("the days %v came back, want %v", got.Days, one.want)
			}
			for _, day := range one.want {
				if _, target := got.Days[day]; !target {
					t.Errorf("%s is missing from %v", day, got.Days)
				}
			}
			if got.Answered != 3 {
				t.Errorf("the vault holds %d answers, want 3", got.Answered)
			}
		})
	}
}

func busy(context.Context, domain.Vault, []string) error {
	return errors.New("the index is busy")
}

// A deck that could not be written is named and left currently. The editor
// from and not left to wonder.
func TestADeckThatCouldNotBeSavedIsNamed(t *testing.T) {
	t.Parallel()
	s := openVault(t, getHandwrittenVault())

	// The deck cannot be replaced, so the editor reports it as unwritten.
	s.env.Host.RefuseWriting("decks/Own.md", fs.ErrPermission)

	assigned, err := s.assigning.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatalf("a deck that could not be written was trouble: %v", err)
	}
	if !slices.Contains(assigned.Unwritten, "decks/Own.md") {
		t.Errorf("the deck that could not be written is %v", assigned.Unwritten)
	}
}

// A deck the index could not be updated for was written all the same.
// Its cards carry the card ids that were minted, so they stand in this session and
// nothing has to mint them a second time.
func TestADeckSavedWithNoIndexUpdateIsNotNamed(t *testing.T) {
	t.Parallel()
	s := openVault(t, getHandwrittenVault())
	assigning := s.newAssignCardIDs(busy)

	assigned, err := assigning.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatalf("an index update that failed was trouble: %v", err)
	}
	if len(assigned.Unwritten) != 0 {
		t.Fatalf("the deck was written and is named as unwritten: %v", assigned.Unwritten)
	}
	if target := read(t, s.vault, "decks/Own.md"); !strings.Contains(target, "## Leaf mold ^") {
		t.Errorf("the deck carries no card id: %q", target)
	}

	status, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != 1 {
		t.Errorf("the marked card stands %d times, want once", len(status))
	}
}

// A vault whose decks are all written reports no unwritten decks.
func TestAVaultWhoseDecksAreSavedNamesNone(t *testing.T) {
	t.Parallel()
	s := openVault(t, getHandwrittenVault())

	assigned, err := s.assigning.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(assigned.Unwritten) != 0 {
		t.Errorf("named %v, want none", assigned.Unwritten)
	}
}

func newFakeClock(start time.Time) *clocktest.Fake {
	source := new(clocktest.Fake)
	source.Set(start)
	return source
}
