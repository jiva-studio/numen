package flashcards_test

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projectionmap"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

// reviewRun is a projection run through the review scheduler, over review presets and schedules.
type reviewRun struct {
	By      review.Scheduler
	Day     review.Day
	Cost    review.AnswerCost
	Days    int
	Retains []int
	Recalls review.RecallChance
	Spent   review.Spent
}

func (r reviewRun) Run(
	ctx context.Context, now time.Time, p review.Preset, schedules map[review.CardID]review.Schedule, unbegun int,
) (projection.Projection, error) {
	by := projectionmap.NewScheduler(r.By, r.Day)
	run := projection.Simulation{
		By:      by,
		Rules:   by,
		Day:     r.Day,
		Cost:    projectionmap.ConvertCostToProjection(r.Cost),
		Days:    r.Days,
		Retains: r.Retains,
		Recalls: nil,
		Spent:   projectionmap.ConvertSpentToProjection(r.Spent),
	}
	if r.Recalls != nil {
		run.Recalls = func(c projection.Card, at time.Time) float64 { return r.Recalls(getSchedule(c), at) }
	}
	return run.Run(ctx, now, projectionmap.ConvertPresetToSettings(p), projectionmap.ConvertSchedulesToCards(schedules), unbegun)
}

func getSchedule(c projection.Card) review.Schedule {
	return review.Schedule{
		Due: c.Due, Last: c.Last, Reps: c.Reps, Lapses: c.Lapses, Stability: c.Stability, Difficulty: c.Difficulty, Phase: c.Phase,
	}
}

func getDaysToLearn(by review.Scheduler, d review.Day, p review.Preset, now time.Time) int {
	rules := projectionmap.NewScheduler(by, d)
	return projection.GetDaysToLearn(rules, rules, d, projectionmap.ConvertPresetToSettings(p), now)
}

func countOverdue(d review.Day, schedules map[review.CardID]review.Schedule, now time.Time) int {
	return projection.CountOverdue(d, projectionmap.ConvertSchedulesToCards(schedules), now)
}

func getFullRecall(review.Schedule, time.Time) float64 { return 1 }
