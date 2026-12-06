// Package presetwire converts presets between the domain types and the schema:
// the numbers are the domain's, and the words are the schema's.
//
// A preset is queried from the editor window and from the review window, and both
// receive the same settings and the same curve.
package presetwire

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// GetSettingsBounds returns how far each setting of a preset may go, as the
// schema carries it. The bounds are the domain's own, so a client draws each field
// with the limits the domain enforces.
func GetSettingsBounds() *api.SettingsBounds {
	return &api.SettingsBounds{
		MinutesADay: getBounds(review.GetMinutesADayBounds()),
		NewADay:     getBounds(review.GetNewADayBounds()),
		ReviewsADay: getBounds(review.GetReviewsADayBounds()),
		Retention:   getBounds(review.GetRetentionBounds()),
		Backlog:     getBounds(review.GetBacklogBounds()),
		Interval:    getBounds(review.GetIntervalBounds()),
		Load:        getBounds(review.GetLoadBounds()),
	}
}

func getBounds(b review.Bounds) *api.Bounds {
	return &api.Bounds{Min: b.Min, Max: b.Max}
}

// ConvertPresetToWire is one preset as the schema carries it.
func ConvertPresetToWire(p review.PresetNote, title string) *api.Preset {
	return &api.Preset{
		Path:     p.Path,
		Title:    title,
		Settings: ConvertSettingsToWire(p.Settings),
		Problems: p.Problems,
		Stops:    ConvertStopReasonToWire(p.Stops),
		StopsOn:  ConvertStopReasonToWire(p.StopsToday),
	}
}

// ConvertStopReasonToWire is why a preset schedules nothing, as the schema names it.
func ConvertStopReasonToWire(s review.StopReason) api.StopReason {
	switch s {
	case review.StoppedNoMinutes:
		return api.StopReasonNoMinutes
	case review.StoppedNoCards:
		return api.StopReasonNoCards
	case review.StoppedNoDay:
		return api.StopReasonNoDay
	case review.StoppedPastDay:
		return api.StopReasonPastDay
	case review.StoppedNoLoad:
		return api.StopReasonNoLoad
	case review.StoppedNoWeek:
		return api.StopReasonNoWeek
	case review.StoppedNothing:
		return api.StopReasonNothing
	default:
		// gomutants:disable-next-line RETURN_ZERO reason="StopReasonUnspecified is the zero value of api.StopReason."
		return api.StopReasonUnspecified
	}
}

// ConvertSettingsToWire is how a preset schedules, as the schema carries it.
func ConvertSettingsToWire(p review.Preset) *api.Settings {
	out := &api.Settings{
		Goal:        ConvertGoalToWire(p.Goal),
		ByDate:      "",
		Counts:      ConvertBudgetUnitToWire(p.Counts),
		MinutesADay: checkedint.ClampInt32(p.MinutesADay),
		NewADay:     checkedint.ClampInt32(p.NewADay),
		ReviewsADay: checkedint.ClampInt32(p.ReviewsADay),
		Retention:   p.Retention,
		Learned:     ConvertRuleToWire(p.Rule),
		Interval:    checkedint.ClampInt32(p.Interval),
		Backlog:     checkedint.ClampInt32(p.Backlog),
		HasEvenLoad: p.IsEvenLoad,
		Load:        make(map[string]int32, len(p.Load)),
	}
	if !p.By.IsZero() {
		out.ByDate = p.By.Format(review.DayLayout)
	}
	for day, share := range p.Load {
		out.Load[review.GetDayName(day)] = checkedint.ClampInt32(share)
	}
	return out
}

// ConvertSettingsFromWire is the settings a client is putting into a preset, in the words
// the core holds them in. A day that is not one and a load kept on something
// that is not a day of the week are the client's to correct.
func ConvertSettingsFromWire(s *api.Settings) (review.Preset, error) {
	if s == nil {
		s = &api.Settings{
			Goal: api.GoalUnspecified, ByDate: "", MinutesADay: 0, NewADay: 0, ReviewsADay: 0, Retention: 0,
			HasEvenLoad: false, Counts: api.BudgetUnitUnspecified, Backlog: 0, Load: nil,
			Learned: api.RuleUnspecified, Interval: 0,
		}
	}
	out := review.Preset{
		Goal:        ConvertGoalFromWire(s.Goal),
		By:          time.Time{},
		Load:        nil,
		Counts:      ConvertBudgetUnitFromWire(s.Counts),
		MinutesADay: int(s.MinutesADay),
		NewADay:     int(s.NewADay),
		ReviewsADay: int(s.ReviewsADay),
		Retention:   s.Retention,
		Rule:        ConvertRuleFromWire(s.Learned),
		Interval:    int(s.Interval),
		Backlog:     int(s.Backlog),
		IsEvenLoad:  s.HasEvenLoad,
	}
	if content := strings.TrimSpace(s.ByDate); content != "" {
		day, err := time.Parse(review.DayLayout, content)
		if err != nil {
			return review.Preset{}, err
		}
		out.By = day
	}
	for _, name := range slices.Sorted(maps.Keys(s.Load)) {
		day, recognized := review.ParseWeekday(name)
		if !recognized {
			return review.Preset{}, errors.New(name + " is not a day of the week")
		}
		if out.Load == nil {
			out.Load = make(map[time.Weekday]int, len(s.Load))
		}
		out.Load[day] = int(s.Load[name])
	}
	return out, nil
}

// ConvertCurveToWire is a curve as the schema carries it.
func ConvertCurveToWire(c flashcards.Curve) *api.Curve {
	out := &api.Curve{
		Goal:      convertCurveGoalToWire(c.Goal),
		Grid:      c.Grid,
		Days:      c.Days,
		At:        make([]*api.Point, 0, len(c.Points)),
		Now:       convertCurvePoint(c.Now),
		Suggested: convertCurvePoint(c.Suggested),
		Decks:     checkedint.ClampInt32(c.Decks),
		Cards:     checkedint.ClampInt32(c.Cards),
		Overdue:   checkedint.ClampInt32(c.Overdue),
		Unbegun:   checkedint.ClampInt32(c.Unbegun),
	}
	for _, one := range c.Points {
		out.At = append(out.At, &api.Point{
			Reviews:  one.Reviews,
			Minutes:  one.Minutes,
			Retained: one.Retained,
			Due:      checkedint.ClampInt32(one.Due),
			Through:  one.Share,
			IsEnough: one.IsEnough,
			Closed:   ConvertBudgetsToWire(one.Closed),
			Short:    checkedint.ClampInt32(one.Short),
			Clears:   checkedint.ClampInt32(one.Clears),
			Learned:  checkedint.ClampInt32(one.Learned),
			Learns:   convertLearnedDay(one.Learns),
			Backlog:  convertBacklog(one.Backlog),
		})
	}
	return out
}

// ConvertBudgetsToWire are the budgets that closed a day, as the schema names them.
func ConvertBudgetsToWire(names projection.BudgetNames) []api.BudgetName {
	// gomutants:disable-next-line INTEGER_INCREMENT reason="Slice capacity hint does not affect observable behavior."
	out := make([]api.BudgetName, 0, len(names))
	for _, one := range names {
		out = append(out, ConvertBudgetToWire(convertClosedToReview(one)))
	}
	return out
}

// ConvertBudgetToWire is one budget, as the schema names it. Every budget the core holds
// is named here, so a budget added to the core is a case added beside them.
func ConvertBudgetToWire(name review.BudgetName) api.BudgetName {
	switch name {
	// gomutants:disable-next-line BRANCH_CASE,RETURN_ZERO reason="ClosedNothing falls through to the same BudgetNameUnspecified zero value."
	case review.ClosedNothing:
		return api.BudgetNameUnspecified
	case review.ClosedMinutes:
		return api.BudgetNameMinutesADay
	case review.ClosedNew:
		return api.BudgetNameNewADay
	case review.ClosedReviews:
		return api.BudgetNameReviewsADay
	case review.ClosedDate:
		return api.BudgetNameByDate
	case review.ClosedBacklog:
		return api.BudgetNameBacklog
	case review.ClosedPaused:
		return api.BudgetNamePaused
	}
	// gomutants:disable-next-line RETURN_ZERO reason="BudgetNameUnspecified is the zero value of api.BudgetName."
	return api.BudgetNameUnspecified
}

func convertCurvePoint(p flashcards.CurvePoint) *api.CurvePoint {
	return &api.CurvePoint{At: checkedint.ClampInt32(p.Index), Value: p.Value, Day: p.Day}
}

// ConvertGoalToWire is which value the control steers, as the schema names it.
func ConvertGoalToWire(g review.Goal) api.Goal {
	switch g {
	case review.GoalMinutes:
		return api.GoalMinutesADay
	case review.GoalRetention:
		return api.GoalRetention
	case review.GoalDate:
		return api.GoalByDate
	default:
		// gomutants:disable-next-line RETURN_ZERO reason="GoalUnspecified is the zero value of api.Goal."
		return api.GoalUnspecified
	}
}

// ConvertGoalFromWire converts the goal a client sent into the domain goal.
func ConvertGoalFromWire(g api.Goal) review.Goal {
	switch g {
	case api.GoalMinutesADay:
		return review.GoalMinutes
	case api.GoalRetention:
		return review.GoalRetention
	case api.GoalByDate:
		return review.GoalDate
	// gomutants:disable-next-line BRANCH_CASE reason="GoalUnspecified and default both return the empty domain goal."
	case api.GoalUnspecified:
		return ""
	default:
		return ""
	}
}

// ConvertRuleToWire is what counts as learned, as the schema names it.
func ConvertRuleToWire(r review.LearnedRule) api.Rule {
	switch r {
	case review.RuleInterval:
		return api.RuleInterval
	case review.RuleRetention:
		return api.RuleRetention
	default:
		// gomutants:disable-next-line RETURN_ZERO reason="RuleUnspecified is the zero value of api.Rule."
		return api.RuleUnspecified
	}
}

// ConvertRuleFromWire converts the learned rule a client sent into the domain rule.
func ConvertRuleFromWire(r api.Rule) review.LearnedRule {
	switch r {
	case api.RuleInterval:
		return review.RuleInterval
	case api.RuleRetention:
		return review.RuleRetention
	// gomutants:disable-next-line BRANCH_CASE reason="RuleUnspecified and default both return the empty domain rule."
	case api.RuleUnspecified:
		return ""
	default:
		return ""
	}
}

// ConvertBudgetUnitToWire is what a day's budget is counted in, as the schema names it.
func ConvertBudgetUnitToWire(u review.BudgetUnit) api.BudgetUnit {
	switch u {
	case review.BudgetUnitCards:
		return api.BudgetUnitCards
	case review.BudgetUnitShows:
		return api.BudgetUnitShows
	default:
		// gomutants:disable-next-line RETURN_ZERO reason="BudgetUnitUnspecified is the zero value of api.BudgetUnit."
		return api.BudgetUnitUnspecified
	}
}

// ConvertBudgetUnitFromWire converts the unit that a client sent for a day's
// budget into the domain's budget unit.
func ConvertBudgetUnitFromWire(u api.BudgetUnit) review.BudgetUnit {
	switch u {
	case api.BudgetUnitCards:
		return review.BudgetUnitCards
	case api.BudgetUnitShows:
		return review.BudgetUnitShows
	// gomutants:disable-next-line BRANCH_CASE reason="BudgetUnitUnspecified and default both return the empty domain budget unit."
	case api.BudgetUnitUnspecified:
		return ""
	default:
		return ""
	}
}

func convertLearnedDay(day int) *int32 {
	if day == projection.LearnsUnasked {
		return nil
	}
	out := checkedint.ClampInt32(day)
	return &out
}

func convertBacklog(days []int) []int32 {
	out := make([]int32, 0, len(days))
	for _, one := range days {
		out = append(out, checkedint.ClampInt32(one))
	}
	return out
}

func convertClosedToReview(name projection.BudgetName) review.BudgetName {
	switch name {
	case projection.ClosedMinutes:
		return review.ClosedMinutes
	case projection.ClosedNew:
		return review.ClosedNew
	case projection.ClosedReviews:
		return review.ClosedReviews
	case projection.ClosedDate:
		return review.ClosedDate
	case projection.ClosedPaused:
		return review.ClosedPaused
	case projection.ClosedNothing:
		return review.ClosedNothing
	default:
		return review.ClosedNothing
	}
}

func convertCurveGoalToWire(g projection.Goal) api.Goal {
	switch g {
	case projection.GoalMinutes:
		return api.GoalMinutesADay
	case projection.GoalRetention:
		return api.GoalRetention
	case projection.GoalDate:
		return api.GoalByDate
	default:
		return api.GoalUnspecified
	}
}
