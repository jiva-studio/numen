package flashcards

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// ErrBothNamed is returned when a session specifies both a deck and a preset.
var ErrBothNamed = errors.New("a session is opened over one deck or over one preset")

// ErrSchedulesNothing indicates the preset has no cards to review today. ErrNoScheduledDeck, ErrPresetPaused,
// ErrBudgetSpent and ErrNoCardsDue are its reasons, and each is an ErrSchedulesNothing.
var (
	ErrSchedulesNothing = errors.New("this preset schedules nothing today")
	ErrNoScheduledDeck  = fmt.Errorf("%w: no deck of this vault is scheduled by it", ErrSchedulesNothing)
	ErrPresetPaused     = fmt.Errorf("%w: it is paused", ErrSchedulesNothing)
	ErrBudgetSpent      = fmt.Errorf("%w: daily budget spent", ErrSchedulesNothing)
	ErrNoCardsDue       = fmt.Errorf("%w: no cards due", ErrSchedulesNothing)
)

// Scope defines the boundaries of a review session.
type Scope struct {
	Deck    string
	Preset  string
	IsNamed bool
}

// QueuedReviewCard is a review card queued for review with its schedule and intervals.
type QueuedReviewCard struct {
	ReviewCard
	Schedule review.Schedule
	Ahead    map[review.Rating]time.Duration
}

// SessionResult contains the queued cards and any unwritten decks or skipped log entries.
type SessionResult struct {
	Queue     []QueuedReviewCard
	Unwritten []string
	Skipped   int
}

// Session builds and orders the cards for a review session.
type Session struct {
	cardIDs     ports.CardIDAssigner
	reviewCards reviewCardSource
	schedules   todaySchedules
	presets     OpenPresetReads
	day         review.Day
	now         ports.Clock
}

// todaySchedules is where a vault's answers leave its cards, read for the day of a session or a count:
// the answers, the scheduler each card is placed by, and the schedules they come to.
type todaySchedules interface {
	readLog(ctx context.Context, v domain.Vault) (ReviewLog, error)
	getAssigner() assigner
	getSchedulesCached(ctx context.Context, v domain.Vault, target ReviewLog, asks assignment) map[review.CardID]review.Schedule
}

func NewSession(
	cardIDs ports.CardIDAssigner, reviewCards reviewCardSource, schedules todaySchedules, presets OpenPresetReads,
	day review.Day, now ports.Clock,
) Session {
	return Session{
		cardIDs: cardIDs, reviewCards: reviewCards, schedules: schedules, presets: presets,
		day: day, now: now,
	}
}

// Execute returns the ordered review queue for the given scope.
func (u Session) Execute(
	ctx context.Context, v domain.Vault, scope Scope,
) (SessionResult, error) {
	if scope.IsNamed && scope.Deck != "" {
		return SessionResult{}, ErrBothNamed
	}
	assigned, err := u.cardIDs.Execute(ctx, v)
	if err != nil {
		return SessionResult{}, err
	}
	reviewCards, err := u.reviewCards.Execute(ctx, v)
	if err != nil {
		return SessionResult{}, err
	}

	target, err := u.schedules.readLog(ctx, v)
	if err != nil {
		return SessionResult{}, err
	}
	reads := u.presets.Execute()
	assign := u.schedules.getAssigner()
	asks, err := assign.getAssignmentFrom(ctx, v, reads, reviewCards)
	if err != nil {
		return SessionResult{}, err
	}
	schedules := u.schedules.getSchedulesCached(ctx, v, target, asks)

	now := u.now.Now()
	day, err := getBudgets(ctx, v, budgetInputs{
		reads: reads, day: u.day, reviewCards: reviewCards, schedules: schedules, log: target,
		delta: assign.scheduler, getScheduler: assign.getScheduler, now: now,
	})
	// gomutants:disable-next-line BRANCH_IF reason="PresetReads cache is already populated for all reviewCard decks by getAssignmentFrom."
	if err != nil {
		return SessionResult{}, err
	}
	holds := day.getAskingBudget(reviewCards, schedules, u.day, now, scope)
	if scope.IsNamed && len(holds.dueCards)+len(holds.newCards) == 0 {
		return SessionResult{}, day.getStopError(scope.Preset)
	}

	dueTable := review.NewDueByDay(u.day)
	for _, s := range schedules {
		dueTable.Add(s.Due)
	}

	out := SessionResult{Queue: nil, Unwritten: assigned.Unwritten, Skipped: target.Skipped}
	out.Queue = queueCards(holds, schedules, asks.policy, dueTable, now)
	return out, nil
}

func queueCards(
	holds cardSelection, schedules map[review.CardID]review.Schedule, policy review.Assignment,
	dueTable *review.DueByDay, now time.Time,
) []QueuedReviewCard {
	queue := make([]QueuedReviewCard, 0, len(holds.dueCards)+len(holds.newCards))
	for _, one := range holds.dueCards {
		s := schedules[one.ID]
		queue = append(queue, QueuedReviewCard{
			ReviewCard: one, Schedule: s, Ahead: getIntervals(policy, dueTable, one.ID, s, now),
		})
	}
	for _, one := range holds.newCards {
		unscheduled := review.Schedule{Due: time.Time{}, Last: time.Time{}, Reps: 0, Lapses: 0, Stability: 0, Difficulty: 0, Phase: 0}
		queue = append(queue, QueuedReviewCard{
			ReviewCard: one,
			Schedule:   unscheduled,
			Ahead:      getIntervals(policy, dueTable, one.ID, unscheduled, now),
		})
	}
	return queue
}

func getIntervals(
	assign review.Assignment, dueTable *review.DueByDay, reviewCard review.CardID,
	s review.Schedule, now time.Time,
) map[review.Rating]time.Duration {
	if assign == nil {
		return nil
	}
	one := assign(reviewCard)
	if one.By == nil {
		return nil
	}
	out := make(map[review.Rating]time.Duration, 4)
	for _, r := range []review.Rating{review.Again, review.Hard, review.Good, review.Easy} {
		due := one.By.Next(s, now, r).Due
		out[r] = one.Preset.GetDueDay(dueTable, now, due).Sub(now)
	}
	return out
}
