package flashcards_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
)

// The session and the curve share one computation of the count a day admits, so the count the
// curve plots at the value the preset stores is the count the sessions of that day return. That
// day is the next one the preset admits: a day with none of the load admits no session, so the
// curve plots the day after it. The day is driven session by session until one returns no cards,
// because a card returning later appears in a later session, so one session is a batch of the day.
func TestTheSessionAndTheCurveAgreeOnTheDay(t *testing.T) {
	t.Parallel()
	// The weekday is read from the vault's own preset, so a light Saturday and a zero
	// load Saturday are read the way the review session reads them.
	const day = 90

	for _, one := range []struct {
		what  string
		front string
		cards int
		gave  func(t *testing.T, s vaulted)
	}{{
		what:  "caught up",
		front: "goal: minutes_a_day\nminutes_a_day: 3\nnew_a_day: 0\n",
		cards: 20,
		gave:  answersAt(20, -1, review.Good),
	}, {
		what:  "a month away",
		front: "goal: minutes_a_day\nminutes_a_day: 2\nnew_a_day: 5\n",
		cards: 40,
		gave:  answersAt(25, -30, review.Good),
	}, {
		what:  "all new",
		front: "goal: minutes_a_day\nminutes_a_day: 2\nnew_a_day: 6\n",
		cards: 40,
	}, {
		what:  "answered once",
		front: "goal: minutes_a_day\nminutes_a_day: 2\nnew_a_day: 6\n",
		cards: 40,
		gave:  answersAt(40, -20, review.Good),
	}, {
		what:  "one card",
		front: "goal: minutes_a_day\nminutes_a_day: 2\nnew_a_day: 6\n",
		cards: 1,
	}, {
		what:  "an empty deck",
		front: "goal: minutes_a_day\nminutes_a_day: 2\nnew_a_day: 6\n",
		cards: 0,
	}, {
		what:  "all Again",
		front: "goal: minutes_a_day\nminutes_a_day: 2\nnew_a_day: 6\n",
		cards: 40,
		gave:  answersAt(20, -30, review.Again),
	}, {
		what:  "all Easy",
		front: "goal: minutes_a_day\nminutes_a_day: 2\nnew_a_day: 6\n",
		cards: 40,
		gave:  answersAt(20, -30, review.Easy),
	}, {
		what:  "a huge backlog",
		front: "goal: minutes_a_day\nminutes_a_day: 5\nnew_a_day: 6\n",
		cards: 120,
		gave:  answersAt(120, -60, review.Good),
	}, {
		what:  "a budget too small",
		front: "goal: minutes_a_day\nminutes_a_day: 1\nnew_a_day: 6\n",
		cards: 40,
		gave:  answersAt(20, -30, review.Good),
	}, {
		what:  "a budget larger than the material",
		front: "goal: minutes_a_day\nminutes_a_day: 1440\nnew_a_day: 9999\n",
		cards: 40,
		gave:  answersAt(20, -30, review.Good),
	}, {
		what:  "a light day",
		front: "goal: minutes_a_day\nminutes_a_day: 4\nnew_a_day: 6\nload: {sat: 50}\n",
		cards: 40,
		gave:  answersAt(20, -30, review.Good),
	}, {
		what:  "a dead day",
		front: "goal: minutes_a_day\nminutes_a_day: 2\nnew_a_day: 6\nload: {sat: 0}\n",
		cards: 40,
		gave:  answersAt(20, -30, review.Good),
	}, {
		what: "every day dead",
		front: "goal: minutes_a_day\nminutes_a_day: 2\nnew_a_day: 6\n" +
			"load: {mon: 0, tue: 0, wed: 0, thu: 0, fri: 0, sat: 0, sun: 0}\n",
		cards: 40,
		gave:  answersAt(20, -30, review.Good),
	}, {
		what:  "paused",
		front: "goal: minutes_a_day\nminutes_a_day: 0\nnew_a_day: 6\n",
		cards: 40,
		gave:  answersAt(20, -30, review.Good),
	}, {
		what:  "a day already partly spent",
		front: "goal: minutes_a_day\nminutes_a_day: 3\nnew_a_day: 6\n",
		cards: 40,
		gave:  newSpentToday(20),
	}, {
		// The counts close a day steered by a date, and the minutes never do.
		what: "counting cards, on a day already partly spent",
		front: fmt.Sprintf("goal: by_date\nby_date: %s\nlearned: interval\ninterval: 5\n"+
			"counts: cards\nnew_a_day: 1\nreviews_a_day: 0\nminutes_a_day: 1\n",
			getSaturday().AddDate(0, 0, day).Format(review.DayLayout)),
		cards: 40,
		gave:  newSpentToday(20),
	}, {
		what: "counting showings, on a day already partly spent",
		front: fmt.Sprintf("goal: by_date\nby_date: %s\nlearned: interval\ninterval: 5\n"+
			"counts: shows\nnew_a_day: 1\nreviews_a_day: 0\nminutes_a_day: 1\n",
			getSaturday().AddDate(0, 0, day).Format(review.DayLayout)),
		cards: 40,
		gave:  newSpentToday(20),
	}, {
		what: "a date",
		front: fmt.Sprintf("goal: by_date\nby_date: %s\nlearned: interval\ninterval: 5\n"+
			"new_a_day: 1\nreviews_a_day: 0\nminutes_a_day: 1\n",
			getSaturday().AddDate(0, 0, day).Format(review.DayLayout)),
		cards: 40,
		gave:  answersAt(15, -30, review.Good),
	}} {
		t.Run(one.what, func(t *testing.T) {
			s := openVault(t, vaulttest.Notes{
				"Term.md":     vaulttest.NewCardModel("Term", term),
				"On.md":       preset(one.front),
				"decks/On.md": deckOf("On", one.cards, 0),
			})
			if one.gave != nil {
				one.gave(t, s)
			}

			read, err := s.getDeckPreset.Execute(t.Context(), s.vault, "decks/On.md")
			if err != nil {
				t.Fatal(err)
			}
			curve, err := s.curves(getSaturday()).Execute(
				t.Context(), s.vault, read.Path, read.Settings)
			if err != nil {
				t.Fatal(err)
			}
			if curve.Now.Index < 0 {
				t.Fatalf("the value the preset holds stands nowhere on the grid %v", curve.Grid)
			}

			pointReviews := curve.Points[curve.Now.Index].Reviews
			reviewCards := s.countDayCards(t, getToday(), getNextAdmittedDay(read.Settings, getToday(), getSaturday()))
			if pointReviews != float64(reviewCards) {
				t.Errorf("the curve draws %v and the day passes %d", pointReviews, reviewCards)
			}
		})
	}
}

func getNextAdmittedDay(p review.Preset, day review.Day, now time.Time) time.Time {
	for range 8 {
		if !p.GetAllowance(day, now, review.Spent{}, 0, 0).IsPaused() {
			return now
		}
		now = day.GetEnd(now)
	}
	return now
}

func answersAt(cards, days int, r review.Rating) func(*testing.T, vaulted) {
	return func(t *testing.T, s vaulted) {
		t.Helper()
		before := s.run(t, getSaturday().AddDate(0, 0, days))
		for i := range cards {
			answerWith(t, before, cardID(i), r, 6*time.Second)
		}
	}
}

func newSpentToday(cards int) func(*testing.T, vaulted) {
	return func(t *testing.T, s vaulted) {
		t.Helper()
		answersAt(cards, -30, review.Good)(t, s)
		this := s.run(t, getSaturday().Add(-time.Hour))
		for i := range 4 {
			answerAgain(t, this, cardID(i), 5*time.Second)
			answer(t, this, cardID(i), 5*time.Second)
		}
	}
}

func newBacklogVault(t *testing.T, front string) vaulted {
	t.Helper()
	s := openVault(t, vaulttest.Notes{
		"Term.md":     vaulttest.NewCardModel("Term", term),
		"On.md":       preset(front),
		"decks/On.md": deckOf("On", 40, 0),
	})
	// Twenty review cards answered long enough ago to be due today, and twenty new
	// cards.
	before := s.run(t, getSaturday().AddDate(0, 0, -30))
	for i := range 20 {
		answer(t, before, cardID(i), 6*time.Second)
	}
	return s
}

// `backlog` sets the share of a day spent on due review cards before any new card
// is returned. It is a share of the day and not a separate budget, so it is
// applied to the single pool that a goal of minutes uses.
func TestTheBacklogShareReturnsWhatTheDayIsSpentOn(t *testing.T) {
	t.Parallel()
	// Four minutes a day for twenty due review cards and twenty new cards, which
	// exceeds what the day can carry of each.
	const day = "goal: minutes_a_day\nminutes_a_day: 4\n"

	all := s0(t, newBacklogVault(t, day+"backlog: 100\n"))
	if all.dueCount != 20 || all.newCount == 0 {
		t.Errorf("giving the debt all of the day asked %+v, want every card dueCount and "+
			"the rest of the day on new ones", all)
	}
	none := s0(t, newBacklogVault(t, day+"backlog: 0\n"))
	if none.newCount != 20 || none.dueCount == 0 {
		t.Errorf("giving the debt none of the day asked %+v, want every new card and "+
			"the rest of the day on dueCount ones", none)
	}
	// An odd day gives the extra card to the debt, so the two are never more
	// than one apart.
	half := s0(t, newBacklogVault(t, day+"backlog: 50\n"))
	if half.dueCount-half.newCount < 0 || half.dueCount-half.newCount > 1 {
		t.Errorf("splitting the day evenly asked %+v", half)
	}
	if half.dueCount == 0 || half.newCount == 0 {
		t.Errorf("splitting the day evenly left one side of it unspent: %+v", half)
	}
}

// A preset naming no share pays the debt first, which is what every preset
// written before the setting existed does.
func TestAPresetNamingNoBacklogShareIsUnchanged(t *testing.T) {
	t.Parallel()
	const day = "goal: minutes_a_day\nminutes_a_day: 4\n"

	was := s0(t, newBacklogVault(t, day+"backlog: 100\n"))
	if got := s0(t, newBacklogVault(t, day)); got != was {
		t.Errorf("a preset naming no share asked %+v, and one naming a hundred %+v", got, was)
	}
	if was.dueCount != 20 {
		t.Errorf("the debt was not paid first: %+v", was)
	}
}

// A side that runs short leaves the rest of the day to the other, so a day is
// never left part spent because one half of it had nothing to offer.
func TestASideThatRunsShortPreservesTheDayToTheOther(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"On.md": preset("goal: retention\nbacklog: 50\n" +
			"new_a_day: 20\nreviews_a_day: 20\nminutes_a_day: 0\n"),
		"decks/On.md": deckOf("On", 40, 0),
	})
	// Two due review cards, and thirty-eight new cards.
	before := s.run(t, getSaturday().AddDate(0, 0, -30))
	for i := range 2 {
		answer(t, before, cardID(i), 6*time.Second)
	}

	sat := s.sessionAt(t, getToday(), getSaturday())
	newCards := unseen(sat)
	if dueCount := countQueue(sat) - newCards; dueCount != 2 || newCards != 20 {
		t.Errorf("the day asked %d dueCount and %d new, want the two dueCount and its twenty new",
			dueCount, newCards)
	}
}

// A goal of a date carries the whole material by its own reckoning, so the
func TestAGoalOfADateReadsNoBacklogShare(t *testing.T) {
	t.Parallel()
	for _, share := range []string{"backlog: 0\n", "backlog: 100\n"} {
		s := newBacklogVault(t, "goal: by_date\nby_date: 2026-09-14\nlearned: retention\n"+share+
			"new_a_day: 1\nreviews_a_day: 1\nminutes_a_day: 0\n")

		sat := s.sessionAt(t, getToday(), getSaturday())
		newCards := unseen(sat)
		// Twenty due and twenty new cards over the ten days to the target day, which is
		// two new cards a day.
		if dueCount := countQueue(sat) - newCards; dueCount != 20 || newCards != 2 {
			t.Errorf("under %q the day asked %d dueCount and %d new, want 20 and 2",
				share, dueCount, newCards)
		}
	}
}

// what a session came to, of each kind.
type session struct{ dueCount, newCount int }

func s0(t *testing.T, s vaulted) session {
	t.Helper()
	sat := s.sessionAt(t, getToday(), getSaturday())
	newCards := unseen(sat)
	return session{dueCount: countQueue(sat) - newCards, newCount: newCards}
}

// The share of the day that goes to the due cards changes the day's content only when the day
// is one pool. A goal of minutes spends one pool on due and new cards, so the share decides how
// many of each are returned. A goal of retention applies a separate count to each side, so the
// order of drawing cannot change either total.
func TestTheBacklogShareMovesOnlyADaySpentFromOnePot(t *testing.T) {
	t.Parallel()
	const minutes = "goal: minutes_a_day\nminutes_a_day: 4\n"
	// Counts larger than either side holds, so nothing but the share could
	// close the day.
	const target = "goal: retention\nnew_a_day: 20\nreviews_a_day: 20\nminutes_a_day: 0\n"

	elapsed := make(map[string]map[int]int, 2)
	for name, day := range map[string]string{"minutes": minutes, "retention": target} {
		elapsed[name] = make(map[int]int)
		for _, share := range []int{100, 50, 0} {
			one := s0(t, newBacklogVault(t, fmt.Sprintf("%sbacklog: %d\n", day, share)))
			elapsed[name][share] = one.dueCount
		}
	}
	if elapsed["minutes"][100] == elapsed["minutes"][0] {
		t.Errorf("a day of one pot asked %d of the debt at every share", elapsed["minutes"][100])
	}
	if elapsed["retention"][100] != elapsed["retention"][0] ||
		elapsed["retention"][100] != elapsed["retention"][50] {
		t.Errorf("a day of a count for each side asked %v of the debt, and the share "+
			"decides nothing there", elapsed["retention"])
	}
}
