package reviewwire

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/neighborhood"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/vaultcount"
)

func TestTheCountOfAVaultKeepsEachOfItsNumbers(t *testing.T) {
	got := NewVaultCardsDue(vaultcount.Result{
		Vault: domain.Vault{ID: "a", Name: "Notes", Path: "/notes"},
		Counts: review.CardsDue{
			ReviewCards: 1, Due: 2, New: 3,
			Decks: []review.DeckCardsDue{
				{Deck: "Words.md", ReviewCards: 4, Due: 5, New: 6, Unbegun: 7, Answered: 8, Learned: 9},
			},
			Presets: []review.PresetCardsDue{{
				Preset: "Sanskrit.md", Decks: 10, Cards: 11, Due: 12, New: 13, Answered: 14,
				ReviewedNew: 15, ReviewedReviews: 16, Took: 17 * time.Second,
				Budget: review.Budget{New: 18, Reviews: 19, Minutes: 20.5},
				Limits: review.Limits{
					New: review.ClosedNew, Reviews: review.ClosedReviews,
					Minutes: review.ClosedMinutes, Backlog: review.ClosedBacklog,
				},
				Stops: review.StoppedNoCards,
			}},
		},
	}, func(path string) string { return "the title of " + path })

	want := &api.VaultCardsDue{
		ID: "a", Name: "Notes", Path: "/notes",
		ReviewCards: 1, Due: 2, New: 3,
		Decks: []*api.DeckCardsDue{
			{Deck: "Words.md", ReviewCards: 4, Due: 5, New: 6, Unbegun: 7, Reviewed: 8, Learned: 9},
		},
		Presets: []*api.PresetCardsDue{{
			Preset: "Sanskrit.md", Title: "the title of Sanskrit.md", Decks: 10, Cards: 11,
			PendingReviews: 12, PendingNew: 13, Reviewed: 14, ReviewedNew: 15, ReviewedReviews: 16,
			DurationMs: 17000, New: 18, Reviews: 19, Minutes: 20.5,
			ClosesNew: "new_a_day", ClosesReviews: "reviews_a_day", ClosesMinutes: "minutes_a_day", ClosesBacklog: "backlog",
			StopsOn: api.StopReasonNoCards,
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the count is %+v, want %+v", got, want)
	}
}

func TestAVaultThatIsNotCountedHasNoNumbers(t *testing.T) {
	counts := review.CardsDue{ReviewCards: 1, Decks: []review.DeckCardsDue{{Deck: "Words.md"}}}
	for _, one := range []struct {
		counted vaultcount.Result
		want    api.VaultCardsDue
	}{
		{vaultcount.Result{IsIndexing: true, Counts: counts}, api.VaultCardsDue{IsIndexing: true}},
		{vaultcount.Result{Failure: errors.New("the disk is full"), Counts: counts}, api.VaultCardsDue{Unread: "review.notCounted"}},
		{vaultcount.Result{Failure: vaultcount.ErrIndexFailed, Counts: counts}, api.VaultCardsDue{Unread: "review.notIndexed"}},
		{vaultcount.Result{Failure: flashcards.ErrNotCarried, Counts: counts}, api.VaultCardsDue{Unread: "error.vaultNotIndexed"}},
	} {
		if got := NewVaultCardsDue(one.counted, nil); !reflect.DeepEqual(got, &one.want) {
			t.Errorf("the count is %+v, want %+v", got, one.want)
		}
	}
}

func TestTheDaysOfAVaultKeepEachOfTheirNumbers(t *testing.T) {
	got, err := NewDaysResponse(flashcards.ReviewCounts{
		Days:     map[string]review.Tally{"2026-03-02": {Answered: 1, Again: 2, Hard: 3, Good: 4, Easy: 5}},
		Due:      map[string]int{"2026-03-05": 8},
		Retained: map[string]review.RecallTally{"2026-03-02": {Tested: 6, Recalled: 7}},
		Streak:   9,
		Answered: 10,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	want := &api.ListReviewDaysResponse{
		Days:     []*api.ReviewDay{{Day: "2026-03-02", Reviewed: 1, Again: 2, Hard: 3, Good: 4, Easy: 5, Tested: 6, Recalled: 7}},
		Due:      []*api.ReviewDay{{Day: "2026-03-05", Reviewed: 8}},
		Streak:   9,
		Reviewed: 10,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the days are %+v, want %+v", got, want)
	}
}

func TestTheCardOfASessionKeepsItsScheduleAndItsPlace(t *testing.T) {
	due := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	got := NewSessionResponse("run", flashcards.SessionResult{
		Queue: []flashcards.QueuedReviewCard{{
			ReviewCard: flashcards.ReviewCard{
				Deck: "Words.md", Section: "Trees", Heading: "Leaf mold",
				ID: review.CardID{Card: "3f4g5h6j7k", Template: "Say it"},
			},
			Schedule: review.Schedule{Due: due, Last: due.AddDate(0, 0, -1), Reps: 1},
			Ahead:    map[review.Rating]time.Duration{review.Good: time.Minute},
		}},
		Unwritten: []string{"Own.md"},
		Skipped:   3,
	})

	want := &api.StartSessionResponse{
		Run: "run",
		Cards: []*api.SessionCard{{
			Deck: "Words.md", Section: "Trees", CardID: "3f4g5h6j7k", Template: "Say it", Heading: "Leaf mold",
			Due: due.Format(review.TimestampLayout), Intervals: &api.Intervals{Good: 60},
		}},
		Unwritten: []string{"Own.md"},
		Skipped:   3,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the session is %+v with the card %+v, want %+v", got, got.Cards[0], want.Cards[0])
	}
}

func TestTheNotesAroundADeckKeepWhichSideNamesTheOther(t *testing.T) {
	got, err := NewNeighborhoodResponse(neighborhood.Neighborhood{
		Notes: []neighborhood.Neighbor{
			{Written: "Mold", Path: "Mold.md", Title: "Mold", Body: "Leaves", Label: "source", IsAmbiguous: true},
			{Path: "Mention.md", Title: "Mention", IsBacklink: true},
		},
		Unread: 4,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	want := &api.GetDeckNeighborhoodResponse{
		Notes: []*api.DeckNeighbor{
			{Address: "Mold", Path: "Mold.md", Title: "Mold", Body: "Leaves", Label: "source", IsPointedAt: true, IsAmbiguous: true},
			{Path: "Mention.md", Title: "Mention"},
		},
		Unread: 4,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the notes are %+v and %+v, want %+v and %+v", got.Notes[0], got.Notes[1], want.Notes[0], want.Notes[1])
	}
}
