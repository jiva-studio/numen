package service

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

func getSpread() map[string]string {
	return map[string]string{
		"Both.md": bothWays,
		"One.md":  oneWay,
		// Its counts stand at what an earlier goal left them, and its minutes are
		// what it is steered by now.
		"Timed.md": "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 6\n" +
			"new_a_day: 2\nreviews_a_day: 1\nretention: 0.9\ncounts: cards\n---\n\n# Timed\n",
		"Counted.md": "---\ntype: preset\ngoal: retention\nretention: 0.9\n" +
			"new_a_day: 8\nreviews_a_day: 30\nminutes_a_day: 15\ncounts: cards\n---\n\n# Counted\n",
		"decks/Verbs.md": newCardModelDeck("Both", "Timed", 100, 0),
		"decks/Nouns.md": newCardModelDeck("One", "Timed", 80, 1000),
		"decks/Roots.md": newCardModelDeck("One", "Counted", 100, 2000),
		"decks/Loose.md": newCardModelDeck("One", "", 60, 3000),
		"decks/Odds.md":  newCardModelDeck("One", "", 60, 4000),
	}
}

// The tile over a preset and the session it opens are one number.
//
// A preset is the whole scope of its own budget, so the cards the count leaves
// for it are the cards a session over it presents, and the count reports that figure.
func TestThePresetTileAndTheSessionItOpensAreOneNumber(t *testing.T) {
	handler, target := newAPI(t, getSpread())
	v := target[0]
	runDays(t, handler, v, 14)
	setNow(handler, getFirstMorning().AddDate(0, 0, 14))

	response := getVaultCount(t, handler, v)
	// Which decks each preset schedules, so the cards a session presents can be checked
	// against the rows they were collected from.
	underMap := make(map[string][]string)
	rows := make(map[string]*api.DeckCardsDue, len(response.Decks))
	for _, one := range response.Decks {
		rows[one.Deck] = one
		p, err := handler.getFlashReview().Schedules.Presets.reads.GetForDeck.Execute(t.Context(), v, one.Deck)
		if err != nil {
			t.Fatal(err)
		}
		underMap[p.Path] = append(underMap[p.Path], one.Deck)
	}

	scopes, clamped := 0, 0
	for _, one := range response.Presets {
		if one.Cards == 0 {
			continue
		}
		scopes++
		want := int(one.PendingReviews + one.PendingNew)
		if want == 0 {
			t.Errorf("the tile over %q available nothing to compare", one.Preset)
		}

		sessionResp, err := handler.StartSession(t.Context(), &api.StartSessionRequest{
			Vault: string(v.ID), Preset: new(one.Preset),
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := len(sessionResp.Cards); got != want {
			t.Errorf("deck %q: got session card count = %d, want %d",
				one.Preset, got, want)
		}

		// What the count leaves under a preset is what its decks were left,
		// gathered by the one pass.
		due, newCards := 0, 0
		for _, deck := range underMap[one.Preset] {
			due += int(rows[deck].Due)
			newCards += int(rows[deck].New)
		}
		if due != int(one.PendingReviews) || newCards != int(one.PendingNew) {
			t.Errorf("deck %q: got due=%d, new=%d; want preset PendingReviews=%d, PendingNew=%d",
				one.Preset, due, newCards, one.PendingReviews, one.PendingNew)
		}

		// Budget allocation restricts counts when configured.
		if min(due, int(one.Reviews))+min(newCards, int(one.New)) < want {
			clamped++
		}
	}
	if scopes != 3 {
		t.Errorf("got scopes = %d, want 3", scopes)
	}
	if clamped == 0 {
		t.Error("no preset clamped by counts")
	}
}

// The count never allocates past the budget it is spending.
//
// Only the budget active for the selected goal constrains daily allocations.
func TestTheCountNeverAllocatesPastTheBudgetItSpends(t *testing.T) {
	for _, one := range []struct {
		what  string
		notes map[string]string
	}{{"lived", getLivedVault()}, {"spread", getSpread()}} {
		t.Run(one.what, func(t *testing.T) {
			handler, target := newAPI(t, one.notes)
			v := target[0]
			runDays(t, handler, v, 14)
			now := getFirstMorning().AddDate(0, 0, 14)
			setNow(handler, now)

			past := 0
			for _, response := range getVaultCount(t, handler, v).Presets {
				if response.Cards == 0 {
					continue
				}
				due, newCards := int(response.PendingReviews), int(response.PendingNew)
				keptReviews, keptNew := int(response.Reviews), int(response.New)

				if response.ClosesReviews != "" && due > keptReviews {
					t.Errorf("%q allocated %d due against the %d reviews it keeps",
						response.Preset, due, keptReviews)
				}
				if response.ClosesNew != "" && newCards > keptNew {
					t.Errorf("%q allocated %d new against the %d it keeps",
						response.Preset, newCards, keptNew)
				}
				// A count standing in the file that the goal does not name is
				// no wall, and this is the vault where that shows.
				if response.ClosesReviews == "" && due > keptReviews {
					past++
				}
				if response.ClosesNew == "" && newCards > keptNew {
					past++
				}
			}
			if past == 0 {
				t.Error("no preset here hands out past a budget its goal leaves idle, " +
					"and the distinction is not under test")
			}
		})
	}
}

// The curve carries the pile currently and the pile day by day, so a band
// under it can be drawn without asking again as the knob moves.
//
// Overdue, unbegun and the cards whose day is still to come are three separate
// counts of the one material, and the band begins where the overdue pile does.
func TestTheCurveCarriesTheBacklogDayByDay(t *testing.T) {
	handler, target := newAPI(t, getLivedVault())
	v := target[0]
	runDays(t, handler, v, 14)
	setNow(handler, getFirstMorning().AddDate(0, 0, 14))

	p := readPresetConfig(t, handler, v, "Sanskrit.md")
	p.Goal = review.GoalMinutes
	writePreset(t, handler, v, "Sanskrit.md", p)
	curveResp := getCurve(t, handler, v, "Sanskrit.md", p)

	overdue, unbegun, cards := curveResp.Overdue, curveResp.Unbegun, curveResp.Cards
	if overdue == 0 || unbegun == 0 {
		t.Fatalf("the vault stands %d overdue and %d unbegun, and neither is under test",
			overdue, unbegun)
	}
	if overdue+unbegun > cards {
		t.Errorf("%d overdue and %d unbegun of %d review cards", overdue, unbegun, cards)
	}

	for i, one := range curveResp.At {
		band := one.Backlog
		if len(band) == 0 {
			t.Fatalf("%v carries no backlog to draw", curveResp.Grid[i])
		}
		// A day too short to carry what falls due adds to the pile, so the
		// band rises as well as falls, and never below nothing.
		for day, backlog := range band {
			if backlog < 0 {
				t.Errorf("%v stands %d behind on day %d", curveResp.Grid[i], backlog, day)
			}
		}
		// The day reported as the clearing day is the first day on which the band is zero.
		first := int32(-1)
		for day, backlog := range band {
			if backlog == 0 {
				first = int32(day) + 1
				break
			}
		}
		if one.Clears != first {
			t.Errorf("%v clears on day %d and its band reaches nothing on day %d",
				curveResp.Grid[i], one.Clears, first)
		}
	}

	// A longer day is never further behind than a shorter one on the same day.
	short, long := curveResp.At[0].Backlog, curveResp.At[len(curveResp.At)-1].Backlog
	for day := range min(len(short), len(long)) {
		if long[day] > short[day] {
			t.Errorf("on day %d the longest day on the range stands %d behind and the "+
				"shortest %d", day, long[day], short[day])
		}
	}
}

// A curve of retention plots what the target costs week after week.
//
// A target does not affect today, so the height is the load over the projected
// days: it increases with the target where no count binds, and is constant at
// every place where a count binds on every projected day.
func TestTheRetentionCurvePlotsWhatTheTargetCosts(t *testing.T) {
	for _, one := range []struct {
		what             string
		newADay, reviews int
		counts           review.BudgetUnit
		isClimbing       bool
	}{
		// A budget of one showing is a day the target cannot spend, whatever the
		// target. Counting cards it could: the one card is presented again for no gain, and
		// how often it returns is determined by the target.
		{"a count binding at every place", 12, 1, review.BudgetUnitShows, false},
		{"counts that never bind", 50, 200, review.BudgetUnitCards, true},
	} {
		t.Run(one.what, func(t *testing.T) {
			handler, target := newAPI(t, getLivedVault())
			v := target[0]
			runDays(t, handler, v, 14)
			setNow(handler, getFirstMorning().AddDate(0, 0, 14))

			p := readPresetConfig(t, handler, v, "Sanskrit.md")
			p.Goal = review.GoalRetention
			p.NewADay, p.ReviewsADay = one.newADay, one.reviews
			p.Counts = one.counts
			writePreset(t, handler, v, "Sanskrit.md", p)
			curveResp := getCurve(t, handler, v, "Sanskrit.md", p)

			least := curveResp.At[0].Minutes
			most := curveResp.At[len(curveResp.At)-1].Minutes
			if least <= 0 {
				t.Fatalf("the easiest target costs %v minutes a day", least)
			}
			switch {
			case one.isClimbing && most <= least*2:
				t.Errorf("asking for %.2f of it back costs %v minutes a day and asking "+
					"for %.2f costs %v", curveResp.Grid[len(curveResp.Grid)-1], most,
					curveResp.Grid[0], least)
			case !one.isClimbing && most != least:
				t.Errorf("a day the count closes at every place costs %v minutes at one "+
					"end of the range and %v at the other", least, most)
			}

			// What the cost buys climbs with it, and is a share of the material.
			for i, item := range curveResp.At {
				if item.Retained < 0 || item.Retained > 1 {
					t.Errorf("%.2f leaves %v of the material in the head",
						curveResp.Grid[i], item.Retained)
				}
			}
			retentionDelta := curveResp.At[len(curveResp.At)-1].Retained -
				curveResp.At[0].Retained
			if one.isClimbing && retentionDelta <= 0 {
				t.Errorf("asking for more of it back kept %v more of it", retentionDelta)
			}
		})
	}
}

// sessionCounts holds review counts for a session.
type sessionCounts struct{ total, due, unbegun int }

func session(t *testing.T, handler *API, v domain.Vault, preset string) sessionCounts {
	t.Helper()
	out, err := handler.StartSession(t.Context(), &api.StartSessionRequest{
		Vault: string(v.ID), Preset: new(preset),
	})
	if err != nil {
		t.Fatal(err)
	}
	target := sessionCounts{total: len(out.Cards)}
	for _, one := range out.Cards {
		if one.IsNew {
			target.unbegun++
			continue
		}
		target.due++
	}
	return target
}

func TestTheBacklogShareMovesTheSessionAndTheProjectionTogether(t *testing.T) {
	target := make(map[int]sessionCounts, 2)
	bands := make(map[int][]int32, 2)

	for _, share := range []int{100, 0} {
		handler, made := newAPI(t, getLivedVault())
		v := made[0]
		runDays(t, handler, v, 20)
		setNow(handler, getFirstMorning().AddDate(0, 0, 20))

		p := readPresetConfig(t, handler, v, "Sanskrit.md")
		p.Goal, p.Backlog = review.GoalMinutes, share
		writePreset(t, handler, v, "Sanskrit.md", p)

		// Evaluate curve for the preset.
		curveResp := getCurve(t, handler, v, "Sanskrit.md", p)
		value := curveResp.Grid[2]
		p.MinutesADay = int(value)
		writePreset(t, handler, v, "Sanskrit.md", p)

		curveResp = getCurve(t, handler, v, "Sanskrit.md", p)
		pos := 2
		if curveResp.Grid[pos] != value {
			t.Fatalf("got grid[%d] = %v, want %v", pos, curveResp.Grid[pos], value)
		}

		one := session(t, handler, v, "Sanskrit.md")
		if got := int(curveResp.At[pos].Reviews); got != one.total {
			t.Errorf("share %d: got reviews = %d, want %d", share, got, one.total)
		}
		target[share], bands[share] = one, curveResp.At[pos].Backlog
	}

	if target[100].due == 0 || target[0].unbegun == 0 {
		t.Fatalf("target[100].due = %d, target[0].unbegun = %d, want non-zero",
			target[100].due, target[0].unbegun)
	}
	if target[100].due == target[0].due {
		t.Errorf("target[100].due == target[0].due (%d), want different",
			target[100].due)
	}
	if target[100].due <= target[0].due {
		t.Errorf("got target[100].due = %d <= target[0].due = %d, want >",
			target[100].due, target[0].due)
	}
	if slices.Equal(bands[100], bands[0]) {
		t.Error("bands[100] and bands[0] are equal, want different")
	}
}
