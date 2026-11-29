package projection

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

type countingAllowanceScheduler struct {
	fakeScheduler
	calls *int
}

func (s countingAllowanceScheduler) GetAllowance(
	p Settings, open time.Time, spent Spent, unbegunCards, daysToLearn int,
) Allowance {
	if s.calls != nil {
		*s.calls++
	}
	return s.fakeScheduler.GetAllowance(p, open, spent, unbegunCards, daysToLearn)
}

type cancelOnLoadScheduler struct {
	fakeScheduler
	loads    *int
	cancelAt int
	cancel   context.CancelFunc
}

func (s cancelOnLoadScheduler) NewLoad() Load {
	*s.loads++
	if *s.loads == s.cancelAt {
		s.cancel()
	}
	return s.fakeScheduler.NewLoad()
}

func TestCurveOutsideGridCreateCurveAndDefaultGoal(t *testing.T) {
	t.Parallel()
	if got := GetOutsideGrid(); got != (CurvePoint{Index: -1, Value: 0, Day: ""}) {
		t.Errorf("GetOutsideGrid() = %+v, want {-1 0 \"\"}", got)
	}

	c := createCurve(GoalMinutes)
	if c.Goal != GoalMinutes || c.Now != GetOutsideGrid() || c.Suggested != GetOutsideGrid() ||
		c.Decks != 0 || c.Cards != 0 || c.Overdue != 0 || c.Unbegun != 0 {
		t.Errorf("createCurve(GoalMinutes) = %+v", c)
	}

	p := Settings{Goal: Goal(""), MinutesADay: 10, Rule: RuleInterval, Interval: 4, Backlog: wholeBacklog}
	got, err := newTestSimulation(2).ComputeCurve(t.Context(), getTestNow(), p, CurveInputs{
		Cards: getOverdueCards(1), RetentionBounds: getRetentionBounds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Goal != GoalMinutes || len(got.Grid) != Points {
		t.Errorf("default goal curve = (Goal:%q len:%d), want (%q, %d)", got.Goal, len(got.Grid), GoalMinutes, Points)
	}
}

func TestMinutesCurveGridBoundsSnappingRetainsLearnsAndSuggested(t *testing.T) {
	t.Parallel()
	p := Settings{Goal: GoalMinutes, MinutesADay: 40, Rule: RuleInterval, Interval: 4, Backlog: wholeBacklog}
	got, err := newTestSimulation(5).ComputeCurve(t.Context(), getTestNow(), p, CurveInputs{
		Cards: getOverdueCards(50), RetentionBounds: getRetentionBounds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Grid[0] != 4 || got.Grid[Points-1] != 100 {
		t.Errorf("minutes grid ends = (%v, %v), want (4, 100)", got.Grid[0], got.Grid[Points-1])
	}
	if got.Points[0].Minutes != 4 || got.Points[Points-1].Minutes != 50 {
		t.Errorf("minutes point ends = (%v, %v), want (4, 50)", got.Points[0].Minutes, got.Points[Points-1].Minutes)
	}
	if got.Points[Points-1].Retained <= 0 {
		t.Errorf("minutes point retained = %v, want > 0", got.Points[Points-1].Retained)
	}

	pLow := p
	pLow.MinutesADay = 1
	gotLow, err := newTestSimulation(2).ComputeCurve(t.Context(), getTestNow(), pLow, CurveInputs{
		Cards: getOverdueCards(50), RetentionBounds: getRetentionBounds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotLow.Grid[0] != 1 {
		t.Errorf("minutes grid[0] for 1m/day = %v, want 1", gotLow.Grid[0])
	}

	pHigh := p
	pHigh.MinutesADay = MinutesInDay - 1
	gotHigh, err := newTestSimulation(1).ComputeCurve(t.Context(), getTestNow(), pHigh, CurveInputs{
		Cards: getOverdueCards(1), RetentionBounds: getRetentionBounds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotHigh.Grid[Points-1] != float64(MinutesInDay-1) {
		t.Errorf("minutes grid[last] for %dm/day = %v, want %d", MinutesInDay-1, gotHigh.Grid[Points-1], MinutesInDay-1)
	}

	runHeavy := newTestSimulation(1)
	runHeavy.Cost = Cost{New: 100 * time.Minute, Review: 100 * time.Minute}
	gotHeavy, err := runHeavy.ComputeCurve(t.Context(), getTestNow(), p, CurveInputs{
		Cards: getOverdueCards(20), RetentionBounds: getRetentionBounds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantSuggested := CurvePoint{Index: Points - 1, Value: float64(MinutesInDay), Day: ""}
	if gotHeavy.Suggested != wantSuggested {
		t.Errorf("all-closed suggested = %+v, want %+v", gotHeavy.Suggested, wantSuggested)
	}

	runForget := newTestSimulation(5)
	runForget.Recalls = func(Card, time.Time) float64 { return 0 }
	pForget := Settings{Goal: GoalMinutes, MinutesADay: 10, Rule: RuleInterval, Interval: 4, Backlog: wholeBacklog}
	gotForget, err := runForget.ComputeCurve(t.Context(), getTestNow(), pForget, CurveInputs{
		Cards: getOverdueCards(1), RetentionBounds: getRetentionBounds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotForget.Points[Points-1].Learns != 3 {
		t.Errorf("minutes Learns without forgetting = %d, want 3", gotForget.Points[Points-1].Learns)
	}
}

func TestRetentionCurveSnappingBoundsSchedulerAndRetentionRule(t *testing.T) {
	t.Parallel()
	pLow := getRetentionSettings(5, 50)
	pLow.Retention = 0.701
	gotLow, err := newTestSimulation(2).ComputeCurve(t.Context(), getTestNow(), pLow, CurveInputs{
		Cards: getOverdueCards(1), RetentionBounds: getRetentionBounds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotLow.Grid[0] != 0.7 || gotLow.Grid[1] != 0.701 {
		t.Errorf("retention low snap = (%v, %v), want (0.7, 0.701)", gotLow.Grid[0], gotLow.Grid[1])
	}

	pHigh := getRetentionSettings(5, 50)
	pHigh.Retention = 0.989
	gotHigh, err := newTestSimulation(2).ComputeCurve(t.Context(), getTestNow(), pHigh, CurveInputs{
		Cards: getOverdueCards(1), RetentionBounds: getRetentionBounds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotHigh.Grid[Points-1] != 0.99 || gotHigh.Grid[Points-2] != 0.989 {
		t.Errorf("retention high snap = (%v, %v), want (0.99, 0.989)", gotHigh.Grid[Points-1], gotHigh.Grid[Points-2])
	}

	open := getTestOpen()
	calls := 0
	pRule := Settings{Goal: GoalRetention, NewADay: 5, ReviewsADay: 50, Retention: 0.85, Rule: RuleRetention, Backlog: wholeBacklog}
	cards := []Card{
		{Due: open.Add(10 * oneDay), Last: open.Add(-2 * oneDay), Reps: 2, Stability: 1, Phase: 2},
		{Due: open.Add(-oneDay), Last: open.Add(-2 * oneDay), Reps: 1, Stability: 1, Phase: 2},
	}
	gotRule, err := newTestSimulation(2).ComputeCurve(t.Context(), getTestNow(), pRule, CurveInputs{
		Cards:           cards,
		RetentionBounds: getRetentionBounds(),
		GetScheduler: func(float64) Scheduler {
			return countingAllowanceScheduler{fakeScheduler: fakeScheduler{placed: nil}, calls: &calls}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls == 0 {
		t.Error("retention curve did not invoke the scheduler returned by GetScheduler")
	}
	if gotRule.Points[0].Learned == gotRule.Points[Points-1].Learned {
		t.Errorf("retention points had identical Learned (%d) across grid", gotRule.Points[0].Learned)
	}
	if gotRule.Points[0].Retained <= 0 || gotRule.Points[0].Reviews <= 0 {
		t.Errorf("retention point[0] = (Retained:%v Reviews:%v), want both > 0",
			gotRule.Points[0].Retained, gotRule.Points[0].Reviews)
	}
}

func TestCurveCancellationAtEveryStage(t *testing.T) {
	t.Parallel()
	pMin := Settings{Goal: GoalMinutes, MinutesADay: 10, Rule: RuleInterval, Interval: 4, Backlog: wholeBacklog}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := newTestSimulation(2).ComputeCurve(canceled, getTestNow(), pMin, CurveInputs{
		Cards:           getOverdueCards(1),
		RetentionBounds: getRetentionBounds(),
		VisitPlaces:     func(int, func(int) error) error { return nil },
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("minutes free-load cancel = %v, want context.Canceled", err)
	}

	ctxPlace, cancelPlace := context.WithCancel(t.Context())
	_, err = newTestSimulation(2).ComputeCurve(ctxPlace, getTestNow(), pMin, CurveInputs{
		Cards:           getOverdueCards(1),
		RetentionBounds: getRetentionBounds(),
		VisitPlaces: func(_ int, each func(int) error) error {
			cancelPlace()
			return each(0)
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("minutes place cancel = %v, want context.Canceled", err)
	}

	ctxMinLearns, cancelMinLearns := context.WithCancel(t.Context())
	minLoads := 0
	runMin := newTestSimulation(2)
	runMin.By = cancelOnLoadScheduler{
		fakeScheduler: fakeScheduler{placed: nil}, loads: &minLoads, cancelAt: 3, cancel: cancelMinLearns,
	}
	_, err = runMin.ComputeCurve(ctxMinLearns, getTestNow(), pMin, CurveInputs{
		Cards: getOverdueCards(1), RetentionBounds: getRetentionBounds(),
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("minutes learns cancel = %v, want context.Canceled", err)
	}

	ctxRetLearns, cancelRetLearns := context.WithCancel(t.Context())
	retLoads := 0
	runRet := newTestSimulation(2)
	pRet := getRetentionSettings(5, 50)
	_, err = runRet.ComputeCurve(ctxRetLearns, getTestNow(), pRet, CurveInputs{
		Cards:           getOverdueCards(1),
		RetentionBounds: getRetentionBounds(),
		GetScheduler: func(float64) Scheduler {
			return cancelOnLoadScheduler{
				fakeScheduler: fakeScheduler{placed: nil}, loads: &retLoads, cancelAt: 2, cancel: cancelRetLearns,
			}
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("retention learns cancel = %v, want context.Canceled", err)
	}
}

func TestDateCurveBoundariesSnappingHorizonAndPoints(t *testing.T) {
	t.Parallel()
	open := getTestOpen()

	pToday := Settings{Goal: GoalDate, By: open, MinutesADay: 30, Retention: 0.9, Rule: RuleInterval, Interval: 1}
	gotToday, err := newTestSimulation(2).ComputeCurve(t.Context(), getTestNow(), pToday, CurveInputs{
		Cards: getOverdueCards(1), RetentionBounds: getRetentionBounds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotToday.Grid, []float64{1}) {
		t.Errorf("date curve for today Grid = %v, want [1]", gotToday.Grid)
	}
	if gotToday.Now.Day != (utcDays{}).GetName(open) {
		t.Errorf("date curve for today Now = %+v, want Day %s", gotToday.Now, (utcDays{}).GetName(open))
	}
	if len(gotToday.Points[0].Backlog) != Ahead {
		t.Errorf("date point backlog len = %d, want %d", len(gotToday.Points[0].Backlog), Ahead)
	}
	if gotToday.Points[0].Retained <= 0 || gotToday.Points[0].Reviews <= 0 || gotToday.Points[0].Minutes <= 0 {
		t.Errorf("date point[0] = (Retained:%v Reviews:%v Minutes:%v), want all > 0",
			gotToday.Points[0].Retained, gotToday.Points[0].Reviews, gotToday.Points[0].Minutes)
	}
	if gotToday.Suggested == GetOutsideGrid() {
		t.Error("date curve for today Suggested = OutsideGrid, want valid suggestion")
	}

	pSnap := Settings{
		Goal: GoalDate, By: open.AddDate(0, 0, 20), MinutesADay: 30, Retention: 0.9, Rule: RuleInterval, Interval: 1,
	}
	gotSnap, err := newTestSimulation(2).ComputeCurve(t.Context(), getTestNow(), pSnap, CurveInputs{
		RetentionBounds: getRetentionBounds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotSnap.Grid[gotSnap.Now.Index] != 20 {
		t.Errorf("date curve snap at day 20: Grid[%d] = %v, want 20", gotSnap.Now.Index, gotSnap.Grid[gotSnap.Now.Index])
	}

	pFar := Settings{
		Goal: GoalDate, By: open.AddDate(0, 0, 100), MinutesADay: 30, Retention: 0.9, Rule: RuleInterval, Interval: 1,
	}
	gotFar, err := newTestSimulation(2).ComputeCurve(t.Context(), getTestNow(), pFar, CurveInputs{
		RetentionBounds: getRetentionBounds(),
		VisitPlaces: func(count int, each func(int) error) error {
			return each(count - 1)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotLen := len(gotFar.Points[len(gotFar.Points)-1].Backlog); gotLen != 201 {
		t.Errorf("far date point backlog len = %d, want 201", gotLen)
	}
}

func TestCurvePointAndSessionHelpers(t *testing.T) {
	t.Parallel()
	open := getTestOpen()
	d := utcDays{}
	if got := getNamedOffset(d, open, d.GetName(open.AddDate(0, 0, -1))); got != 0 {
		t.Errorf("getNamedOffset(yesterday) = %d, want 0", got)
	}

	var retained RetentionByDay
	addRetention(&retained, 1, 0.5)
	addRetention(&retained, 2, 0.75)
	proj := Projection{
		Days:     3,
		Retained: retained,
		Admitted: []bool{false, true, true},
		Reviewed: []int{9, 4, 5},
		Spent:    []time.Duration{6 * time.Minute, 12 * time.Minute, 30 * time.Minute},
		Closed:   []BudgetNames{{ClosedPaused}, {ClosedMinutes}, {}},
		Backlog:  []int{3, 2, 1},
		Through:  []float64{0, 0.5, 1},
	}

	dp := createDatePoint(proj, 1)
	if dp.Reviews != 4 || !slices.Equal(dp.Closed, BudgetNames{ClosedMinutes}) {
		t.Errorf("createDatePoint(admitted) = (Reviews:%v Closed:%v), want (4, [minutes_a_day])", dp.Reviews, dp.Closed)
	}

	ptsZero := []Point{
		{Short: 0, IsEnough: true, Minutes: 5},
		{Short: 0, IsEnough: true, Minutes: 0},
	}
	if got := findSuggestedDate(ptsZero, []float64{1, 2}, []string{"d1", "d2"}, 0); got.Index != 0 {
		t.Errorf("findSuggestedDate(minutesADay=0) = %+v, want Index 0", got)
	}

	if got := buildPoint(proj); got.Retained != 0.75 {
		t.Errorf("buildPoint.Retained = %v, want 0.75", got.Retained)
	}
	if got := getSessionClosed(proj); !slices.Equal(got, BudgetNames{ClosedMinutes}) {
		t.Errorf("getSessionClosed = %v, want [minutes_a_day]", got)
	}
	if got := buildSessionPoint(proj); got.Reviews != 4 || got.Minutes != 12 {
		t.Errorf("buildSessionPoint = (Reviews:%v Minutes:%v), want (4, 12)", got.Reviews, got.Minutes)
	}
	if got := getSessionMinutes(proj); got != 12 {
		t.Errorf("getSessionMinutes = %v, want 12", got)
	}
}
