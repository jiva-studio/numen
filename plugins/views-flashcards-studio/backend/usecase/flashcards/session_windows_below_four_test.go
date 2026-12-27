package flashcards_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// under each of the four is the moment that scheduler brings the card back.
func TestTheWindowsBelowTheFourAreTheCardsOwnSchedulers(t *testing.T) {
	t.Parallel()
	// Share of cards each deck's preset schedules for recall, keyed by deck.
	shares := map[string]float64{"decks/Roots.md": 0.99, "decks/Terms.md": 0.9}
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", "---\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n"+
			"\n## Say it\n\n### Front\n\n{{Word}}\n\n### Back\n\n{{Meaning}}\n"),
		"Tight.md": vaulttest.NewPreset("Tight", "---\ntype: preset\ngoal: retention\nretention: 0.99\n---\n\n# Tight\n"),
		"decks/Roots.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n"+
			"  - to: Tight\n    role: ref\n    type: preset\n---\n"+
			"\n## Root ^k7m2xq9fzp\n\n[[Term]]\n\n### Word\n\nbhu\n\n### Meaning\n\nto be\n", vaulttest.NewPresetLink("Tight", "Tight.md")),
		"decks/Terms.md": vaulttest.NewDeck("---\ntype: deck\n---\n" +
			"\n## Term ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nsandhi\n\n### Meaning\n\njoining\n"),
	})

	// Both cards are in review, so each is scheduled by its own scheduler and the
	// four windows are read from a schedule and not from a blank card.
	pos := time.Date(2026, 9, 5, 10, 0, 0, 0, time.UTC)
	record := s.run(t, pos.AddDate(0, 0, -200))
	for _, card := range []string{"k7m2xq9fzp", "3f4g5h6j7k"} {
		on := review.CardID{Card: card, Template: "Say it"}
		if _, err := record.Answer(t.Context(), on, review.Good, 0); err != nil {
			t.Fatal(err)
		}
	}

	session := flashcards.NewSession(
		s.assigning, s.standings, s.schedules,
		s.presets, getToday(), newFakeClock(pos),
	)
	target, err := session.Execute(t.Context(), s.vault, flashcards.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if len(target.Queue) != 2 {
		t.Fatalf("%d cards were asked", len(target.Queue))
	}

	observed := map[float64]time.Duration{}
	for _, one := range target.Queue {
		share, named := shares[one.Deck]
		if !named {
			t.Fatalf("a card of %s was asked", one.Deck)
		}
		want := review.NewFSRSAt(share).Next(one.Schedule, pos, review.Good).Due.Sub(pos)
		if one.Ahead[review.Good] != want {
			t.Errorf("%s comes back in %v at a share of %g, and the window says %v",
				one.Deck, want, share, one.Ahead[review.Good])
		}
		observed[share] = want
	}
	if observed[0.99] == observed[0.9] {
		t.Fatal("the two presets leave the card in the same place, and this test says nothing")
	}
}

// The window under a button is the day the card is due again. The scheduler works out an
// interval and the preset chooses a day inside the tolerance around it, in one function that the
// button goes through too, so a preset evening its load names the day it moved the card to.
func TestTheWindowsBelowTheFourNameTheDayTheCardReachesBackOn(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		what   string
		isEven bool
	}{{"an even load", true}, {"no even load", false}} {
		s := openVault(t, vaulttest.Notes{
			"Term.md": vaulttest.NewCardModel("Term", term),
			"On.md": preset(fmt.Sprintf("goal: minutes_a_day\nminutes_a_day: 1440\n"+
				"new_a_day: 0\nreviews_a_day: 9999\neven_load: %t\n", one.isEven)),
			"decks/On.md": deckOf("On", 60, 0),
		})
		// Every review card put into review long ago, so each is recalled in days
		// and the placement has a window to move it in.
		for _, days := range []int{40, 25} {
			run := s.run(t, getSaturday().AddDate(0, 0, -days))
			for i := range 60 {
				answer(t, run, cardID(i), 4*time.Second)
			}
		}

		// One card answered at a time, each a second after the last, so the day
		// stays the one day and nothing but the placement can move a card off
		// the day the scheduler named. What a button names is a day, so the day
		// is what is compared.
		request, differ, worst := 0, 0, time.Duration(0)
		for step := range 60 {
			pos := getSaturday().Add(time.Duration(step) * time.Second)
			sat := s.sessionAt(t, getToday(), pos)
			if len(sat.Queue) == 0 {
				break
			}
			card := sat.Queue[0]
			response, named := card.Ahead[review.Good]
			if !named {
				t.Fatalf("under %s a card was asked with no window under its buttons", one.what)
			}
			if _, err := s.run(t, pos).Answer(
				t.Context(), card.ID, review.Good, 0,
			); err != nil {
				t.Fatal(err)
			}
			schedules, err := s.schedules.Execute(t.Context(), s.vault)
			if err != nil {
				t.Fatal(err)
			}
			request++
			came, names := schedules[card.ID].Due, pos.Add(response)
			if getToday().GetName(came) != getToday().GetName(names) {
				differ++
				if off := came.Sub(names); off > worst || -off > worst {
					worst = max(off, -off)
				}
			}
		}
		if request == 0 {
			t.Fatalf("under %s no card was asked, and this test says nothing", one.what)
		}
		if differ != 0 {
			t.Errorf("under %s %d of %d cards came back somewhere else than their button said, "+
				"the worst by %v", one.what, differ, request, worst)
		}
	}
}

func reviewCards(sat flashcards.SessionResult) []review.CardID {
	out := make([]review.CardID, 0, len(sat.Queue))
	for _, one := range sat.Queue {
		out = append(out, one.ID)
	}
	return out
}

func getReviewCard(pos int) review.CardID {
	return review.CardID{Card: cardID(pos), Template: "Say it"}
}
