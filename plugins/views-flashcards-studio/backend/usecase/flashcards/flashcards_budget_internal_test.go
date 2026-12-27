package flashcards

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

func TestBudgetInternals(t *testing.T) {
	ctx := t.Context()
	v := domain.Vault{ID: "v1"}
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	day := review.Day{Starts: 0, In: time.UTC}

	errLinks := errors.New("links failed")
	readsErr := presets.NewOpenReads(presets.Config{Links: stubLinkQueries{linksErr: errLinks}}).Execute()
	c1 := ReviewCard{ID: review.CardID{Card: "c1", Template: "T"}, Deck: "decks/A.md"}
	c2 := ReviewCard{ID: review.CardID{Card: "c2", Template: "T"}, Deck: "decks/B.md"}
	if _, err := getBudgets(ctx, v, budgetInputs{
		reads:        readsErr,
		day:          day,
		reviewCards:  []ReviewCard{c1},
		schedules:    map[review.CardID]review.Schedule{},
		delta:        review.NewFSRS(),
		getScheduler: newSchedulerAt,
		now:          now,
	}); !errors.Is(err, errLinks) {
		t.Fatalf("expected links error from getBudgets, got %v", err)
	}

	env := vaulttest.New(t, vaulttest.Notes{
		"DatePreset.md": vaulttest.NewPreset("DatePreset", "---\ntype: preset\ngoal: by_date\nby_date: 2026-07-10\nnew_a_day: 100\nreviews_a_day: 100\n---\n"),
		"decks/A.md":    vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: DatePreset\n    role: ref\n    type: preset\n---\n", vaulttest.NewPresetLink("DatePreset", "DatePreset.md")),
		"decks/B.md":    vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: DatePreset\n    role: ref\n    type: preset\n---\n", vaulttest.NewPresetLink("DatePreset", "DatePreset.md")),
	})
	deckPresets := presets.NewOpenReads(presets.Config{
		Readers: env.Ports.Readers,
		Writers: env.Ports.Writers,
		Links:   env.Queries,
		Notes:   env.Queries,
		Index:   indexNothing,
		Now:     newFakeClock(now),
		Day:     day,
	})
	b, err := getBudgets(ctx, env.Vault, budgetInputs{
		reads:        deckPresets.Execute(),
		day:          day,
		reviewCards:  []ReviewCard{c1, c2},
		schedules:    map[review.CardID]review.Schedule{},
		delta:        review.NewFSRS(),
		getScheduler: newSchedulerAt,
		now:          now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if b.decks["decks/A.md"] != "DatePreset.md" {
		t.Fatalf("expected decks map populated, got %+v", b.decks)
	}
	if b.allowances["DatePreset.md"].admits.Keeps.New != 1 {
		t.Fatalf("expected date goal with time to learn to pace 2 cards at 1/day, got %d",
			b.allowances["DatePreset.md"].admits.Keeps.New)
	}

	envNear := vaulttest.New(t, vaulttest.Notes{
		"DatePreset.md": vaulttest.NewPreset("DatePreset", "---\ntype: preset\ngoal: by_date\nby_date: 2026-06-12\nnew_a_day: 100\nreviews_a_day: 100\n---\n"),
		"decks/A.md":    vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: DatePreset\n    role: ref\n    type: preset\n---\n", vaulttest.NewPresetLink("DatePreset", "DatePreset.md")),
		"decks/B.md":    vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: DatePreset\n    role: ref\n    type: preset\n---\n", vaulttest.NewPresetLink("DatePreset", "DatePreset.md")),
	})
	presetsNear := presets.NewOpenReads(presets.Config{
		Readers: envNear.Ports.Readers,
		Writers: envNear.Ports.Writers,
		Links:   envNear.Queries,
		Notes:   envNear.Queries,
		Index:   indexNothing,
		Now:     newFakeClock(now),
		Day:     day,
	})
	bNear, err := getBudgets(ctx, envNear.Vault, budgetInputs{
		reads:        presetsNear.Execute(),
		day:          day,
		reviewCards:  []ReviewCard{c1, c2},
		schedules:    map[review.CardID]review.Schedule{},
		delta:        review.NewFSRS(),
		getScheduler: newSchedulerAt,
		now:          now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if bNear.allowances["DatePreset.md"].admits.Keeps.New != 2 {
		t.Fatalf("expected date goal with no time to learn to begin both unbegun cards today, got %d",
			bNear.allowances["DatePreset.md"].admits.Keeps.New)
	}

	totals := groupSpentByPreset(map[string]review.Spent{
		"decks/A.md": {Answered: 2, New: 1, Reviews: 3, Took: 5 * time.Second},
		"decks/B.md": {Answered: 4, New: 2, Reviews: 6, Took: 7 * time.Second},
	}, map[string]string{
		"decks/A.md": "P.md",
		"decks/B.md": "P.md",
	})
	if totals["P.md"].Reviews != 9 || totals["P.md"].New != 3 || totals["P.md"].Answered != 6 || totals["P.md"].Took != 12*time.Second {
		t.Fatalf("unexpected sumSpentByPreset: %+v", totals["P.md"])
	}

	share := &allowance{
		admits: review.Allowance{New: 5, Reviews: 5, Minutes: time.Minute},
		cost:   review.AnswerCost{New: time.Second, Review: time.Second},
		counts: review.BudgetUnitCards,
	}
	bCharge := &budgets{
		reviewCardPresets: map[review.CardID]string{c1.ID: "missing.md", c2.ID: "paused.md"},
		allowances: map[string]*allowance{
			"paused.md": {
				admits: review.Allowance{New: 5, Reviews: 5, Minutes: time.Minute, Stops: review.StoppedNoMinutes},
			},
		},
	}
	if bCharge.applyCharge(share, c1.ID, false) {
		t.Fatal("expected false charging card with missing preset")
	}
	if bCharge.applyCharge(share, c2.ID, false) {
		t.Fatal("expected false charging card with paused preset")
	}

	bStop := &budgets{
		allowances: map[string]*allowance{
			"none.md":   {spentStats: review.Spent{Answered: 0}},
			"spent1.md": {spentStats: review.Spent{Answered: 1}},
		},
	}
	if err := bStop.getStopError("none.md"); err == nil || !strings.Contains(err.Error(), "no cards due") {
		t.Fatalf("expected no cards due error for Answered=0, got %v", err)
	}
	if err := bStop.getStopError("spent1.md"); err == nil || !strings.Contains(err.Error(), "daily budget spent") {
		t.Fatalf("expected daily budget spent error for Answered=1, got %v", err)
	}

	bAsk := &budgets{
		reviewCardPresets: map[review.CardID]string{c1.ID: "P.md", c2.ID: "P.md"},
		allowances: map[string]*allowance{
			"P.md": {
				admits: review.Allowance{
					Keeps:   review.Budget{New: 10, Reviews: 10, Minutes: 10},
					New:     10,
					Reviews: 10,
					Minutes: 10 * time.Minute,
				},
				cost:   review.AnswerCost{New: time.Second, Review: time.Second},
				counts: review.BudgetUnitCards,
			},
		},
	}
	candidates := bAsk.getAskingBudget(
		[]ReviewCard{c1, c2},
		map[review.CardID]review.Schedule{
			c1.ID: {Due: now.Add(-time.Hour), Reps: 1},
			c2.ID: {Due: now.Add(-time.Hour), Reps: 1},
		},
		day, now, Scope{Deck: "decks/A.md"},
	)
	if len(candidates.dueCards) != 1 || candidates.dueCards[0].Deck != "decks/A.md" {
		t.Fatalf("expected only decks/A.md due card in scope, got %+v", candidates.dueCards)
	}

	ds := &deckShare{deck: "decks/A.md", dueCards: []int{0, 1}, newCards: []int{0, 1}, debt: 2, begun: 3}
	rem := ds.countRemainingCards(budgetAllocation{dueCards: []bool{true, false}, newCards: []bool{false, true}})
	if rem != 2 {
		t.Fatalf("expected 2 remaining cards, got %d", rem)
	}
	bTime := &budgets{
		spentByDeck: map[string]review.Spent{"decks/A.md": {Took: 10 * time.Second}},
	}
	gotTime := bTime.getTimeSpent(ds, review.AnswerCost{Review: 3 * time.Second, New: 4 * time.Second})
	if gotTime != 28*time.Second {
		t.Fatalf("expected 28s time spent, got %v", gotTime)
	}

	reg := &shareRegistry{shares: make(map[string]map[string]*deckShare)}
	gotShare := reg.getShare("P.md", "decks/A.md")
	if !reflect.DeepEqual(*gotShare, deckShare{deck: "decks/A.md"}) {
		t.Fatalf("expected zero-initialized deckShare, got %+v", *gotShare)
	}

	bSpend := &budgets{
		reviewCardPresets: map[review.CardID]string{c1.ID: "01-paused.md", c2.ID: "02-active.md"},
		decks:             map[string]string{"decks/C.md": "02-active.md"},
		spentByDeck:       map[string]review.Spent{"decks/C.md": {Reviews: 1, New: 1, Took: time.Second}},
		allowances: map[string]*allowance{
			"01-paused.md": {
				admits: review.Allowance{Stops: review.StoppedNoMinutes},
			},
			"02-active.md": {
				admits: review.Allowance{
					Keeps:   review.Budget{New: 5, Reviews: 5, Minutes: 5},
					New:     5,
					Reviews: 5,
					Minutes: 5 * time.Minute,
				},
				cost:   review.AnswerCost{New: time.Second, Review: time.Second},
				counts: review.BudgetUnitCards,
			},
		},
	}
	collected := bSpend.collectShares([]ReviewCard{c2}, []ReviewCard{c1})
	if !slices.Equal(collected.order, []string{"01-paused.md", "02-active.md"}) {
		t.Fatalf("expected sorted shares order, got %v", collected.order)
	}
	if _, hasC := collected.shares["02-active.md"]["decks/C.md"]; !hasC {
		t.Fatal("expected deck with prior activity in shares")
	}
	alloc := bSpend.recordSpend([]ReviewCard{c2}, []ReviewCard{c1})
	if !alloc.dueCards[0] || alloc.newCards[0] {
		t.Fatalf("expected active preset card allocated and paused skipped, got %+v", alloc)
	}

	emptyShare := &deckShare{deck: "decks/C.md", dueIndex: 5, newIndex: 5}
	emptyAlloc := budgetAllocation{}
	bSpend.computePresetAllocation(bSpend.allowances["02-active.md"], []*deckShare{emptyShare}, nil, nil, &emptyAlloc)
	if emptyShare.dueIndex != 0 || emptyShare.newIndex != 0 {
		t.Fatalf("expected spendPreset to reset dueIndex and newIndex to 0, got %d, %d",
			emptyShare.dueIndex, emptyShare.newIndex)
	}

	bDiv := &budgets{
		spentByDeck: map[string]review.Spent{
			"decks/A.md": {Reviews: 2, New: 1, Took: 10 * time.Second},
			"decks/B.md": {Reviews: 5, New: 5, Took: 100 * time.Second},
		},
	}
	oneAllow := &allowance{
		admits: review.Allowance{
			Keeps: review.Budget{Reviews: 4, New: 2, Minutes: 1},
		},
		cost: review.AnswerCost{Review: 5 * time.Second, New: 6 * time.Second},
	}
	divShares := bDiv.divide(oneAllow, []*deckShare{
		{deck: "decks/A.md", dueCards: []int{0, 1}, newCards: []int{0}},
		{deck: "decks/B.md", dueCards: nil, newCards: nil},
	})
	if divShares[0].admits.Reviews != 0 || divShares[1].admits.Reviews != 0 {
		t.Fatalf("expected clamped 0 review shares, got %d and %d",
			divShares[0].admits.Reviews, divShares[1].admits.Reviews)
	}
	if divShares[1].admits.New != 0 || divShares[1].admits.Minutes != 0 {
		t.Fatalf("expected clamped 0 new and minutes on deck B, got %+v", divShares[1].admits)
	}

	advShare := &deckShare{dueCards: []int{0, 1}, newCards: []int{0}}
	advShare.advancePastOthers(budgetAllocation{dueCards: []bool{true, false}, newCards: []bool{true}})
	if advShare.dueIndex != 1 || advShare.newIndex != 1 {
		t.Fatalf("expected advancePastOthers to advance to 1,1, got %d,%d", advShare.dueIndex, advShare.newIndex)
	}
}
