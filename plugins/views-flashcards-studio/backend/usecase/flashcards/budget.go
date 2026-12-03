package flashcards

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projectionmap"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// budgets tracks daily allowances, review card assignments, and deck review progress per preset.
type budgets struct {
	reviewCardPresets map[review.CardID]string
	allowances        map[string]*allowance
	decks             map[string]string
	cards             map[string]int
	reviewedCards     map[review.CardID]bool
	spentByDeck       map[string]review.Spent
}

// allowance tracks daily budget limits, review costs, and consumption for a preset.
type allowance struct {
	admits     review.Allowance
	cost       review.AnswerCost
	counts     review.BudgetUnit
	spentStats review.Spent
}

// budgetInputs is what the daily budgets are calculated from.
type budgetInputs struct {
	reads        ports.PresetReads
	day          review.Day
	reviewCards  []ReviewCard
	schedules    map[review.CardID]review.Schedule
	log          ReviewLog
	delta        review.Scheduler
	getScheduler func(retention float64) review.Scheduler
	now          time.Time
}

func getBudgets(ctx context.Context, v domain.Vault, in budgetInputs) (*budgets, error) {
	reads, day, reviewCards, schedules := in.reads, in.day, in.reviewCards, in.schedules
	log, delta, pos, now := in.log, in.delta, in.getScheduler, in.now
	out := &budgets{
		reviewCardPresets: make(map[review.CardID]string, len(reviewCards)),
		allowances:        make(map[string]*allowance),
		decks:             nil,
		cards:             make(map[string]int),
		reviewedCards:     nil,
		spentByDeck:       nil,
	}
	survey, err := readPresetSurvey(ctx, v, reads, reviewCards, schedules, out)
	if err != nil {
		return nil, err
	}

	out.decks = survey.presetByDeck
	deckCounts := make(map[string]review.BudgetUnit, len(survey.presetByDeck))
	for deck, path := range survey.presetByDeck {
		deckCounts[deck] = survey.settings[path].Counts
	}
	named := day.GetName(now)
	out.reviewedCards = review.GetReviewed(day, named, log.Answers)

	out.spentByDeck = review.GetSpentUnder(day, named, log.Answers, survey.in, deckCounts)
	elapsed := groupSpentByPreset(out.spentByDeck, survey.presetByDeck)

	costed := review.GetCostUnder(delta, log.Answers, out.reviewCardPresets)
	for path, p := range survey.settings {
		cost, target := costed[path]
		if !target {
			cost = review.GetDefaultCost()
		}
		// Target date goals scale daily review allowances by learning duration.
		// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="Non-date goals ignore the learning-days parameter."
		learn := 0
		if p.Goal == review.GoalDate {
			rules := projectionmap.NewScheduler(pos(p.Retention), day)
			learned := projection.GetDaysToLearn(rules, rules, day, projectionmap.ConvertPresetToSettings(p), now)
			learn = projectionmap.ConvertDaysToLearn(learned)
		}
		out.allowances[path] = &allowance{
			admits:     p.GetAllowance(day, now, elapsed[path], survey.unstarted[path], learn),
			cost:       cost,
			counts:     p.Counts,
			spentStats: elapsed[path],
		}
	}
	return out, nil
}

// presetSurvey contains preset associations and settings discovered from review cards.
type presetSurvey struct {
	presetByDeck map[string]string
	in           map[review.CardID]string
	settings     map[string]review.Preset
	unstarted    map[string]int
}

func readPresetSurvey(
	ctx context.Context, v domain.Vault, reads ports.PresetReads, reviewCards []ReviewCard,
	schedules map[review.CardID]review.Schedule, out *budgets,
) (presetSurvey, error) {
	sv := presetSurvey{
		presetByDeck: make(map[string]string, len(reviewCards)),
		in:           make(map[review.CardID]string, len(reviewCards)),
		settings:     make(map[string]review.Preset),
		unstarted:    make(map[string]int),
	}
	for _, one := range reviewCards {
		path, recognized := sv.presetByDeck[one.Deck]
		if !recognized {
			p, err := reads.GetForDeck(ctx, v, one.Deck)
			if err != nil {
				return presetSurvey{}, err
			}
			path = p.Path
			sv.presetByDeck[one.Deck] = path
			if _, target := sv.settings[path]; !target {
				sv.settings[path] = p.Settings
			}
		}
		out.reviewCardPresets[one.ID] = path
		sv.in[one.ID] = one.Deck
		out.cards[path]++
		if _, reply := schedules[one.ID]; !reply {
			sv.unstarted[path]++
		}
	}
	return sv, nil
}

func groupSpentByPreset(
	spentByDeck map[string]review.Spent, presetByDeck map[string]string,
) map[string]review.Spent {
	elapsed := make(map[string]review.Spent, len(presetByDeck))
	for deck, one := range spentByDeck {
		sum := elapsed[presetByDeck[deck]]
		sum.Answered += one.Answered
		sum.New += one.New
		sum.Reviews += one.Reviews
		sum.Took += one.Took
		elapsed[presetByDeck[deck]] = sum
	}
	return elapsed
}

func (b *budgets) applyCharge(share *allowance, reviewCard review.CardID, isNew bool) bool {
	one, target := b.allowances[b.reviewCardPresets[reviewCard]]
	if !target || one.admits.IsPaused() {
		return false
	}
	counted := one.counts.IsCharged(b.reviewedCards[reviewCard])
	cost := one.cost.Review
	if isNew {
		cost = one.cost.New
	}
	if !one.hasCapacity(isNew, counted, cost) || !share.hasCapacity(isNew, counted, cost) {
		return false
	}
	one.recordSpend(isNew, counted, cost)
	share.recordSpend(isNew, counted, cost)
	return true
}

func (a *allowance) hasCapacity(isNew, counted bool, cost time.Duration) bool {
	remaining, closes := a.admits.Reviews, a.admits.Limits.Reviews
	if isNew {
		remaining, closes = a.admits.New, a.admits.Limits.New
	}
	if counted && closes != review.ClosedNothing && remaining <= 0 {
		return false
	}
	return a.admits.Limits.Minutes == review.ClosedNothing || a.admits.Minutes >= cost
}

func (a *allowance) recordSpend(isNew, counted bool, cost time.Duration) {
	if counted {
		if isNew {
			a.admits.New--
		} else {
			a.admits.Reviews--
		}
	}
	a.admits.Minutes -= cost
}

// cardSelection holds due and new review cards selected for review.
type cardSelection struct {
	dueCards []ReviewCard
	newCards []ReviewCard
}

func (b *budgets) isAllowed(one ReviewCard, scope Scope) bool {
	if scope.IsNamed {
		return b.reviewCardPresets[one.ID] == scope.Preset
	}
	return scope.Deck == "" || one.Deck == scope.Deck
}

func (b *budgets) getStopError(preset string) error {
	one, scheduling := b.allowances[preset]
	switch {
	case !scheduling:
		return fmt.Errorf("%w: no deck of this vault is scheduled by it", ErrSchedulesNothing)
	case one.admits.IsPaused():
		return fmt.Errorf("%w: it is paused", ErrSchedulesNothing)
	case one.spentStats.Answered > 0:
		return fmt.Errorf("%w: daily budget spent", ErrSchedulesNothing)
	default:
		return fmt.Errorf("%w: no cards due", ErrSchedulesNothing)
	}
}

func (b *budgets) getAskingBudget(
	reviewCards []ReviewCard, schedules map[review.CardID]review.Schedule,
	day review.Day, now time.Time, scope Scope,
) cardSelection {
	var dueCards, newCards []ReviewCard
	for _, one := range reviewCards {
		s, reply := schedules[one.ID]
		switch {
		case !reply:
			newCards = append(newCards, one)
		case day.IsDue(s, now):
			dueCards = append(dueCards, one)
		}
	}
	slices.SortStableFunc(dueCards, func(a, b ReviewCard) int {
		return schedules[a.ID].Due.Compare(schedules[b.ID].Due)
	})

	allocations := b.recordSpend(dueCards, newCards)
	var out cardSelection
	for item, one := range dueCards {
		if allocations.dueCards[item] && b.isAllowed(one, scope) {
			out.dueCards = append(out.dueCards, one)
		}
	}
	for entry, one := range newCards {
		if allocations.newCards[entry] && b.isAllowed(one, scope) {
			out.newCards = append(out.newCards, one)
		}
	}
	return out
}

// budgetAllocation indicates which candidate cards were accepted by the budget.
type budgetAllocation struct{ dueCards, newCards []bool }

// deckShare tracks review card indices and budget consumption for a deck.
type deckShare struct {
	deck               string
	dueCards, newCards []int
	dueIndex, newIndex int
	debt, begun        int
}

func (q *deckShare) countRemainingCards(out budgetAllocation) int {
	target := 0
	for _, item := range q.dueCards {
		if !out.dueCards[item] {
			target++
		}
	}
	for _, entry := range q.newCards {
		if !out.newCards[entry] {
			target++
		}
	}
	return target
}

func (b *budgets) getTimeSpent(q *deckShare, cost review.AnswerCost) time.Duration {
	return b.spentByDeck[q.deck].Took +
		time.Duration(q.debt)*cost.Review + time.Duration(q.begun)*cost.New
}

func (b *budgets) recordSpend(dueCards, newCards []ReviewCard) budgetAllocation {
	out := budgetAllocation{dueCards: make([]bool, len(dueCards)), newCards: make([]bool, len(newCards))}
	shares := b.collectShares(dueCards, newCards)
	for _, path := range shares.order {
		one, target := b.allowances[path]
		if !target || one.admits.IsPaused() {
			continue
		}
		b.computePresetAllocation(one, shares.getSortedShares(path), dueCards, newCards, &out)
	}
	return out
}

// shareRegistry holds deck shares grouped by preset path.
type shareRegistry struct {
	shares map[string]map[string]*deckShare
	order  []string
}

func (k *shareRegistry) getShare(path, deck string) *deckShare {
	decks, target := k.shares[path]
	if !target {
		decks = make(map[string]*deckShare)
		k.shares[path] = decks
		k.order = append(k.order, path)
	}
	one, target := decks[deck]
	if !target {
		one = &deckShare{deck: deck, dueCards: nil, newCards: nil, dueIndex: 0, newIndex: 0, debt: 0, begun: 0}
		decks[deck] = one
	}
	return one
}

func (k *shareRegistry) getSortedShares(path string) []*deckShare {
	decks := make([]*deckShare, 0, len(k.shares[path]))
	for _, q := range k.shares[path] {
		decks = append(decks, q)
	}
	slices.SortFunc(decks, func(a, b *deckShare) int {
		return strings.Compare(a.deck, b.deck)
	})
	return decks
}

func (b *budgets) collectShares(dueCards, newCards []ReviewCard) *shareRegistry {
	shares := &shareRegistry{shares: make(map[string]map[string]*deckShare), order: nil}
	for i, one := range dueCards {
		q := shares.getShare(b.reviewCardPresets[one.ID], one.Deck)
		q.dueCards = append(q.dueCards, i)
	}
	for i, one := range newCards {
		q := shares.getShare(b.reviewCardPresets[one.ID], one.Deck)
		q.newCards = append(q.newCards, i)
	}
	// Decks with prior activity today retain their share allocation.
	for deck, path := range b.decks {
		if _, elapsed := b.spentByDeck[deck]; elapsed {
			shares.getShare(path, deck)
		}
	}
	slices.Sort(shares.order)
	return shares
}

func (b *budgets) computePresetAllocation(
	one *allowance, decks []*deckShare, dueCards, newCards []ReviewCard, out *budgetAllocation,
) {
	shares := b.divide(one, decks)
	for i, q := range decks {
		b.assignCards(&shares[i], q, dueCards, newCards, out)
	}
	remaining := make(map[string]int, len(decks))
	for _, q := range decks {
		remaining[q.deck] = q.countRemainingCards(*out)
	}
	slices.SortStableFunc(decks, func(x, y *deckShare) int {
		return cmp.Or(
			cmp.Compare(remaining[y.deck], remaining[x.deck]),
			cmp.Compare(b.getTimeSpent(x, one.cost), b.getTimeSpent(y, one.cost)),
		)
	})
	for _, q := range decks {
		q.dueIndex, q.newIndex = 0, 0
		overVal := *one
		b.assignCards(&overVal, q, dueCards, newCards, out)
	}
}

func (b *budgets) divide(one *allowance, decks []*deckShare) []allowance {
	reviews := make([]int, len(decks))
	begun := make([]int, len(decks))
	minutes := make([]int, len(decks))
	for item, q := range decks {
		elapsed := b.spentByDeck[q.deck]
		reviews[item] = len(q.dueCards) + elapsed.Reviews
		begun[item] = len(q.newCards) + elapsed.New
		minutes[item] = int(time.Duration(len(q.dueCards))*one.cost.Review +
			time.Duration(len(q.newCards))*one.cost.New + elapsed.Took)
	}
	keeps := one.admits.Keeps
	reviews = review.DivideBudget(keeps.Reviews, reviews)
	begun = review.DivideBudget(keeps.New, begun)
	minutes = review.DivideBudget(int(keeps.Minutes*float64(time.Minute)), minutes)

	out := make([]allowance, len(decks))
	for entry, q := range decks {
		elapsedVal := b.spentByDeck[q.deck]
		out[entry] = *one
		out[entry].admits.Reviews = max(0, reviews[entry]-elapsedVal.Reviews)
		out[entry].admits.New = max(0, begun[entry]-elapsedVal.New)
		out[entry].admits.Minutes = max(0, time.Duration(minutes[entry])-elapsedVal.Took)
	}
	return out
}

func (b *budgets) assignCards(share *allowance, q *deckShare, dueCards, newCards []ReviewCard, out *budgetAllocation) {
	for {
		q.advancePastOthers(*out)
		debt, begun := q.dueIndex < len(q.dueCards), q.newIndex < len(q.newCards)
		if !debt && !begun {
			return
		}
		// Prioritize debt or new cards according to preset ratio policy.
		if share.admits.IsNextCardDebt(q.debt, q.begun, debt, begun) {
			if card := dueCards[q.dueCards[q.dueIndex]]; b.applyCharge(share, card.ID, false) {
				out.dueCards[q.dueCards[q.dueIndex]] = true
				q.debt++
			}
			q.dueIndex++
			continue
		}
		if card := newCards[q.newCards[q.newIndex]]; b.applyCharge(share, card.ID, true) {
			out.newCards[q.newCards[q.newIndex]] = true
			q.begun++
		}
		q.newIndex++
	}
}

func (q *deckShare) advancePastOthers(out budgetAllocation) {
	for q.dueIndex < len(q.dueCards) && out.dueCards[q.dueCards[q.dueIndex]] {
		q.dueIndex++
	}
	for q.newIndex < len(q.newCards) && out.newCards[q.newCards[q.newIndex]] {
		q.newIndex++
	}
}
