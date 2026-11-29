package projection

import (
	"slices"
	"testing"
	"time"
)

type sundaySlowScheduler struct {
	fakeScheduler
}

func (s sundaySlowScheduler) GetEndings(c Card, at time.Time) (recalled, forgotten Card) {
	recalled, forgotten = s.fakeScheduler.GetEndings(c, at)
	if c.IsNew() && at.Weekday() == time.Sunday {
		recalled.Due = at.Add(oneDay)
		recalled.Stability = 0.5
	}
	return recalled, forgotten
}

type spyStepScheduler struct {
	fakeScheduler
	lastStability  *float64
	againStability float64
	newDueDays     int
	weekdays       *[]time.Weekday
}

func (s spyStepScheduler) GetEndings(c Card, at time.Time) (recalled, forgotten Card) {
	if s.lastStability != nil {
		*s.lastStability = c.Stability
	}
	if s.weekdays != nil {
		*s.weekdays = append(*s.weekdays, at.Weekday())
	}
	recalled, forgotten = s.fakeScheduler.GetEndings(c, at)
	if c.IsNew() && s.newDueDays > 0 {
		recalled.Due = at.Add(time.Duration(s.newDueDays) * oneDay)
	}
	if s.againStability != 0 {
		forgotten.Stability = s.againStability
	}
	return recalled, forgotten
}

type sameDayNewScheduler struct {
	fakeScheduler
}

func (s sameDayNewScheduler) GetEndings(c Card, at time.Time) (recalled, forgotten Card) {
	recalled, forgotten = s.fakeScheduler.GetEndings(c, at)
	if c.IsNew() {
		recalled.Due = at.Add(time.Hour)
	}
	return recalled, forgotten
}

type noDebtRules struct {
	fakeScheduler
}

func (noDebtRules) IsNextCardDebt(Allowance, int, int, bool, bool) bool {
	return false
}

func TestSimulationZeroValuesAndDuration(t *testing.T) {
	t.Parallel()
	if got := newNoCost(); got != (Cost{}) {
		t.Errorf("newNoCost() = %+v, want zero", got)
	}
	if got := newNoSpent(); got != (Spent{}) {
		t.Errorf("newNoSpent() = %+v, want zero", got)
	}
	if got := newNoCard(); got != (Card{}) {
		t.Errorf("newNoCard() = %+v, want zero", got)
	}
	if got := createEmptyAllowance(); got != (Allowance{}) {
		t.Errorf("createEmptyAllowance() = %+v, want zero", got)
	}
	if got := (Simulation{Days: -1}).GetDurationDays(); got != Ahead {
		t.Errorf("GetDurationDays(-1) = %d, want %d", got, Ahead)
	}
	if got := (Simulation{Days: 0}).GetDurationDays(); got != Ahead {
		t.Errorf("GetDurationDays(0) = %d, want %d", got, Ahead)
	}
	if got := (Simulation{Days: 1}).GetDurationDays(); got != 1 {
		t.Errorf("GetDurationDays(1) = %d, want 1", got)
	}
}

func TestGetDaysToLearnChecksAllSevenWeekdaysAndZeroLoad(t *testing.T) {
	t.Parallel()
	by := sundaySlowScheduler{fakeScheduler: fakeScheduler{placed: nil}}
	p := getRetentionSettings(1, 1)
	p.Interval = 2
	if got := GetDaysToLearn(by, by, utcDays{}, p, getTestNow()); got != 2 {
		t.Errorf("GetDaysToLearn with slow Sunday = %d, want 2", got)
	}

	var seenWeekdays []time.Weekday
	spy := spyStepScheduler{fakeScheduler: fakeScheduler{placed: nil}, weekdays: &seenWeekdays}
	pSkip := getRetentionSettings(1, 1)
	pSkip.Interval = 1
	pSkip.Load = map[time.Weekday]int{time.Monday: 0}
	if got := GetDaysToLearn(spy, spy, utcDays{}, pSkip, getTestNow()); got != 0 {
		t.Errorf("GetDaysToLearn skipping Monday = %d, want 0", got)
	}
	if slices.Contains(seenWeekdays, time.Monday) {
		t.Errorf("GetDaysToLearn answered on zero-load Monday: %v", seenWeekdays)
	}
}

func TestGetScheduleAfterShowing(t *testing.T) {
	t.Parallel()
	run := newTestSimulation(2)
	open := getTestOpen()
	ends := utcDays{}.GetEnd(open)
	p := getRetentionSettings(1, 1)

	notDue := Card{Due: ends, Last: open.Add(-oneDay), Reps: 3, Stability: 2, Phase: 2}
	if got := run.getScheduleAfterShowing(notDue, open, ends, p, nil); got != notDue {
		t.Errorf("not-due card changed to %+v, want %+v", got, notDue)
	}

	due := Card{Due: open, Last: open.Add(-oneDay), Reps: 3, Stability: 2, Phase: 2}
	if got := run.getScheduleAfterShowing(due, open, ends, p, nil); got.Reps != 4 {
		t.Errorf("due card reps = %d, want 4", got.Reps)
	}

	unbegun := Card{Due: ends.Add(oneDay)}
	if got := run.getScheduleAfterShowing(unbegun, open, ends, p, nil); got.IsNew() || got.Reps != 1 {
		t.Errorf("unbegun card stepped to %+v, want reps=1", got)
	}
}

func TestCanReachGoalAndCountShort(t *testing.T) {
	t.Parallel()
	run := newTestSimulation(1)
	open := getTestOpen()
	delta := open.Add(2 * oneDay)
	p := Settings{Goal: GoalDate, By: open.AddDate(0, 0, 2), Rule: RuleInterval, Interval: 2}

	dueNow := Card{Due: open, Last: open.Add(-oneDay), Reps: 1, Stability: 1, Phase: 2}
	if !run.canReachGoal(p, dueNow, open, delta) {
		t.Error("card due now should reach interval 2 before delta")
	}

	atDelta := Card{Due: delta, Last: delta.Add(-oneDay), Reps: 1, Stability: 1, Phase: 2}
	if run.canReachGoal(p, atDelta, open, delta) {
		t.Error("card due at delta cannot be answered before delta")
	}

	pOne := p
	pOne.Interval = 1
	if !run.canReachGoal(pOne, Card{Due: delta}, open, delta) {
		t.Error("new card with Due at delta should still be answered on open")
	}

	farDue := Card{
		Due: open.AddDate(0, 0, 1050), Last: open.AddDate(0, 0, 1049), Reps: 1, Stability: 1, Phase: 2,
	}
	if !run.canReachGoal(p, farDue, open, open.AddDate(0, 0, 1060)) {
		t.Error("card due past mostAnswers days should jump to its due day and reach goal")
	}

	var offMonDays []time.Weekday
	offMonRun := newTestSimulation(1)
	offMonRun.By = spyStepScheduler{fakeScheduler: fakeScheduler{placed: nil}, weekdays: &offMonDays}
	pOffMon := p
	pOffMon.Load = map[time.Weekday]int{open.Weekday(): 0}
	overdue := Card{Due: open.Add(-5 * oneDay), Last: open.Add(-6 * oneDay), Reps: 1, Stability: 1, Phase: 2}
	if !offMonRun.canReachGoal(pOffMon, overdue, open, open.Add(2*oneDay)) {
		t.Error("overdue card should be answered on the next active day")
	}
	if slices.Contains(offMonDays, open.Weekday()) {
		t.Errorf("overdue card was answered on zero-load day %v: %v", open.Weekday(), offMonDays)
	}
	if len(offMonDays) == 0 || offMonDays[0] != open.Add(oneDay).Weekday() {
		t.Errorf("first answered weekday = %v, want %v", offMonDays, open.Add(oneDay).Weekday())
	}

	pShort := Settings{Goal: GoalDate, By: open.AddDate(0, 0, 2), Rule: RuleInterval, Interval: 30}
	if got := run.countShort(pShort, nil, 1, open); got != 1 {
		t.Errorf("countShort(1 unreviewed) = %d, want 1", got)
	}
	pZeroBy := pShort
	pZeroBy.By = time.Time{}
	if got := run.countShort(pZeroBy, getOverdueCards(2), 3, open); got != 0 {
		t.Errorf("countShort(zero By, interval 30) = %d, want 0", got)
	}
	pMinutes := pShort
	pMinutes.Goal = GoalMinutes
	if got := run.countShort(pMinutes, getOverdueCards(2), 3, open); got != 0 {
		t.Errorf("countShort(GoalMinutes, interval 30) = %d, want 0", got)
	}
}

func TestStepStabilityFloorNewCardPlacementAndRecallWeighing(t *testing.T) {
	t.Parallel()
	open := getTestOpen()
	p := getRetentionSettings(1, 1)
	p.IsEvenLoad = true

	seenStability := -1.0
	spy := spyStepScheduler{
		fakeScheduler:  fakeScheduler{placed: nil},
		lastStability:  &seenStability,
		againStability: 2,
		newDueDays:     2,
	}
	run := newTestSimulation(1)
	run.By = spy

	nonNewZero := Card{Due: open, Last: open.Add(-oneDay), Reps: 1, Stability: 0, Phase: 2}
	run.step(nonNewZero, open, p, nil)
	if seenStability != LeastStability {
		t.Errorf("non-new card stability passed to scheduler = %v, want %v", seenStability, LeastStability)
	}

	seenStability = -1.0
	run.Recalls = func(Card, time.Time) float64 { return 0 }
	on := run.By.NewLoad()
	on.Add(open.Add(2 * oneDay))
	gotNew := run.step(Card{}, open, p, on)
	if seenStability != 0 {
		t.Errorf("new card stability passed to scheduler = %v, want 0", seenStability)
	}
	if !gotNew.Due.Equal(open.Add(oneDay)) {
		t.Errorf("new card due = %v, want %v (placed on lighter day)", gotNew.Due, open.Add(oneDay))
	}

	run.Recalls = func(Card, time.Time) float64 { return 0.5 }
	c := Card{Due: open, Last: open.Add(-2 * oneDay), Reps: 1, Stability: 2, Difficulty: 2, Phase: 2}
	gotBlend := run.step(c, open, p, nil)
	if gotBlend.Stability != 3.0 || gotBlend.Difficulty != 2.5 {
		t.Errorf("blended (S, D) = (%v, %v), want (3.0, 2.5)", gotBlend.Stability, gotBlend.Difficulty)
	}
}

func TestCreateFallsGetAnswersMapGetSortedCardsAndCreateProjection(t *testing.T) {
	t.Parallel()
	open := getTestOpen()
	run := newTestSimulation(3)
	on := run.By.NewLoad()
	base := on.GetDayNumber(open)
	atBoundary := []Card{{Due: open.Add(3 * oneDay), Last: open, Reps: 1, Stability: 1, Phase: 2}}
	falls := createFalls(atBoundary, 3, on, base)
	for i, dayCards := range falls {
		if len(dayCards) != 0 {
			t.Errorf("falls[%d] = %v, want empty for card due at day == days", i, dayCards)
		}
	}

	pEven := getRetentionSettings(10, 10)
	pEven.IsEvenLoad = true
	cards := []Card{
		{Due: open.Add(-oneDay), Last: open.Add(-2 * oneDay), Reps: 1, Stability: 1, Phase: 2},
		{Due: open.Add(2 * oneDay), Last: open, Reps: 1, Stability: 2, Phase: 2},
	}
	gotEven, err := run.Run(t.Context(), getTestNow(), pEven, cards, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotEven.Load, []int{1, 1, 1}) {
		t.Errorf("even-load with pre-existing day-2 card = %v, want [1 1 1]", gotEven.Load)
	}

	run.Retains = []int{-1, 0, 2, 3}
	answers := run.getAnswersMap(3)
	if len(answers) != 2 || !answers[0] || !answers[2] || answers[-1] || answers[3] {
		t.Errorf("getAnswersMap(3) = %v, want {0:true 2:true}", answers)
	}

	unsorted := []Card{{Due: open.Add(2 * oneDay)}, {Due: open.Add(oneDay)}}
	sorted := getSortedCards(unsorted)
	if !sorted[0].Due.Equal(open.Add(oneDay)) {
		t.Errorf("getSortedCards[0].Due = %v, want %v", sorted[0].Due, open.Add(oneDay))
	}

	proj := run.createProjection(5, getOverdueCards(3), 2, getTestNow(), Settings{Goal: GoalRetention, Rule: RuleInterval})
	if proj.Days != 5 || proj.ReviewsADay != 0 || proj.MinutesADay != 0 || proj.Answered != 0 ||
		proj.ReviewCards != 5 || proj.Seen != 3 || proj.Due != 0 || proj.Learned != 0 ||
		proj.Learns != NeverLearns || proj.Short != 0 {
		t.Errorf("createProjection(interval) = %+v", proj)
	}
	projRet := run.createProjection(5, nil, 0, getTestNow(), Settings{Goal: GoalRetention, Rule: RuleRetention})
	if projRet.Learns != LearnsUnasked {
		t.Errorf("createProjection(retention).Learns = %d, want %d", projRet.Learns, LearnsUnasked)
	}
	projDate := run.createProjection(5, nil, 0, getTestNow(), Settings{Goal: GoalDate, Rule: RuleInterval})
	if projDate.Learns != LearnsUnasked {
		t.Errorf("createProjection(date).Learns = %d, want %d", projDate.Learns, LearnsUnasked)
	}

	if got := run.getDaysToLearnGoal(Settings{Goal: GoalDate, Rule: RuleInterval, Interval: 4}, getTestNow()); got <= 0 {
		t.Errorf("getDaysToLearnGoal(GoalDate) = %d, want > 0", got)
	}
	if got := run.getDaysToLearnGoal(Settings{Goal: GoalRetention, Rule: RuleInterval, Interval: 4}, getTestNow()); got != 0 {
		t.Errorf("getDaysToLearnGoal(GoalRetention) = %d, want 0", got)
	}
}

func TestFinalizeProjectionAndRunMetrics(t *testing.T) {
	t.Parallel()
	run := newTestSimulation(2)
	open := getTestOpen()

	outTwo := Projection{Admitted: []bool{true, true}, Reviewed: []int{3, 1}}
	cards := []Card{
		{Due: open.Add(-2 * oneDay)},
		{Due: open.Add(-oneDay)},
		{Due: open},
	}
	run.finalizeProjection(&outTwo, 6*time.Minute, cards, open)
	if outTwo.ReviewsADay != 2 || outTwo.MinutesADay != 3 || outTwo.Due != 2 {
		t.Errorf("finalize(2 admitted) = (R:%v M:%v Due:%d), want (2, 3, 2)", outTwo.ReviewsADay, outTwo.MinutesADay, outTwo.Due)
	}

	outOne := Projection{Admitted: []bool{true}, Reviewed: []int{4}}
	run.finalizeProjection(&outOne, 2*time.Minute, nil, open)
	if outOne.ReviewsADay != 4 || outOne.MinutesADay != 2 {
		t.Errorf("finalize(1 admitted) = (R:%v M:%v), want (4, 2)", outOne.ReviewsADay, outOne.MinutesADay)
	}

	outZero := Projection{Admitted: []bool{false}, Reviewed: []int{0}}
	run.finalizeProjection(&outZero, 0, nil, open)
	if outZero.ReviewsADay != 0 || outZero.MinutesADay != 0 {
		t.Errorf("finalize(0 admitted) = (R:%v M:%v), want (0, 0)", outZero.ReviewsADay, outZero.MinutesADay)
	}

	pDate := Settings{Goal: GoalDate, By: open.AddDate(0, 0, 2), Rule: RuleInterval, Interval: 30}
	gotDate, err := newTestSimulation(2).Run(t.Context(), getTestNow(), pDate, getOverdueCards(2), 1)
	if err != nil {
		t.Fatal(err)
	}
	if gotDate.Short != 3 || gotDate.Learns != LearnsUnasked {
		t.Errorf("date run = (Short:%d Learns:%d), want (3, %d)", gotDate.Short, gotDate.Learns, LearnsUnasked)
	}

	gotEmptyDate, err := newTestSimulation(1).Run(t.Context(), getTestNow(), pDate, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if gotEmptyDate.Learns != LearnsUnasked {
		t.Errorf("empty date run Learns = %d, want %d", gotEmptyDate.Learns, LearnsUnasked)
	}

	pMin := Settings{Goal: GoalMinutes, MinutesADay: 1, Rule: RuleInterval, Interval: 4, Backlog: wholeBacklog}
	gotMin, err := newTestSimulation(1).Run(t.Context(), getTestNow(), pMin, getOverdueCards(2), 0)
	if err != nil {
		t.Fatal(err)
	}
	if gotMin.ReviewsADay != 1 || gotMin.MinutesADay != 1 || gotMin.Due != 1 {
		t.Errorf("1-min run = (R:%v M:%v Due:%d), want (1, 1, 1)", gotMin.ReviewsADay, gotMin.MinutesADay, gotMin.Due)
	}
}

func TestSimulationDayStateAndReset(t *testing.T) {
	t.Parallel()
	open := getTestOpen()
	run := newTestSimulation(2)
	cards := []Card{
		{Due: open.Add(2 * oneDay), Last: open, Reps: 1, Stability: 2, Phase: 2},
		{Due: open.Add(oneDay), Last: open, Reps: 1, Stability: 1, Phase: 2},
	}
	on := run.By.NewLoad()
	p := Settings{Goal: GoalMinutes, MinutesADay: 10, Rule: RuleInterval, Interval: 4, Backlog: wholeBacklog}
	d := run.createSimulationDay(simulationSetup{
		days: 2, base: on.GetDayNumber(open), open: open, p: p, daysToLearn: 0, cards: cards,
		falls: [][]int{{0, 1}, nil}, on: on, reckoned: newLearnedCount(run.By, p, cards, open), unreviewed: 1,
	})
	if d.today != 0 || d.used != 0 || d.reply != 0 || d.observed != 0 || d.begun != 0 ||
		d.charged != 0 || d.reviewed != 0 || d.take != 0 || d.next != 0 {
		t.Fatalf("createSimulationDay initialized non-zero counters: %+v", d)
	}

	d.used = 5 * time.Minute
	d.reply = 3
	d.observed = 2
	d.begun = 1
	d.charged = 4
	d.reviewed = 2
	d.closed = BudgetNames{ClosedMinutes}
	d.isDebtDone = true
	d.isRepeatDone = true
	d.isNewDone = true
	d.due = []int{99}
	d.take = 1
	d.next = 1
	d.showings = []int{3, 4}
	d.again = []int{0}

	d.startDay(0)
	if d.used != 0 || d.reply != 0 || d.observed != 0 || d.begun != 0 || d.charged != 0 || d.reviewed != 0 ||
		len(d.closed) != 0 || d.isDebtDone || d.isRepeatDone || d.isNewDone ||
		d.take != 0 || d.next != 0 || !slices.Equal(d.showings, []int{0, 0}) || len(d.again) != 0 {
		t.Fatalf("startDay did not reset state: %+v", d)
	}
	if !slices.Equal(d.due, []int{1, 0}) {
		t.Errorf("startDay did not sort falls[0] by due: %v, want [1 0]", d.due)
	}

	d.preset.MinutesADay = 0
	d.startDay(1)
	if !d.isDebtDone || !d.isRepeatDone || !d.isNewDone {
		t.Errorf("paused startDay done flags = (%v, %v, %v), want all true", d.isDebtDone, d.isRepeatDone, d.isNewDone)
	}

	d.sim.Rules = noDebtRules{fakeScheduler: fakeScheduler{placed: nil}}
	d.isDebtDone = false
	d.due = []int{0}
	d.take = 0
	d.isNewDone = true
	if d.isDebtNext() {
		t.Error("isDebtNext should delegate to Rules when hasDue is true")
	}

	d.isDebtDone = true
	d.isNewDone = false
	d.remaining = 1
	if d.isRepeat() {
		t.Error("isRepeat should be false when new cards remain")
	}

	d.again = []int{2}
	d.next = 0
	if got := d.getCardIndex(true); got != 2 {
		t.Errorf("getCardIndex(true) = %d, want 2", got)
	}
}

func TestSimulationDayBudgetsInterleavingAndCarryover(t *testing.T) {
	t.Parallel()
	runSpent := newTestSimulation(2)
	runSpent.Spent = Spent{New: 1, Reviews: 1, Took: time.Minute}
	gotSpent, err := runSpent.Run(t.Context(), getTestNow(), getRetentionSettings(2, 2), getOverdueCards(4), 4)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotSpent.Load, []int{2, 4}) {
		t.Errorf("run with day-0 Spent Load = %v, want [2 4]", gotSpent.Load)
	}

	pNewOne := Settings{Goal: GoalMinutes, MinutesADay: 10, NewADay: 0, Rule: RuleInterval, Interval: 4, Backlog: wholeBacklog}
	gotNewOne, err := newTestSimulation(2).Run(t.Context(), getTestNow(), pNewOne, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if gotNewOne.Seen != 1 || !slices.Equal(gotNewOne.Load, []int{1, 1}) {
		t.Errorf("1 unreviewed card under GoalMinutes = (Seen:%d Load:%v), want (1, [1 1])", gotNewOne.Seen, gotNewOne.Load)
	}

	pMinNew := Settings{Goal: GoalMinutes, MinutesADay: 2, Rule: RuleInterval, Interval: 4, Backlog: wholeBacklog}
	gotMinNew, err := newTestSimulation(1).Run(t.Context(), getTestNow(), pMinNew, nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	if gotMinNew.Load[0] != 2 || gotMinNew.Seen != 2 || gotMinNew.Spent[0] != 2*time.Minute ||
		!slices.Equal(gotMinNew.Closed[0], BudgetNames{ClosedMinutes}) {
		t.Errorf("minutes limit on new cards = (Load:%d Seen:%d Spent:%v Closed:%v)",
			gotMinNew.Load[0], gotMinNew.Seen, gotMinNew.Spent[0], gotMinNew.Closed[0])
	}

	pInterleave := Settings{Goal: GoalMinutes, MinutesADay: 2, Rule: RuleInterval, Interval: 4, Backlog: 50}
	gotInterleave, err := newTestSimulation(1).Run(t.Context(), getTestNow(), pInterleave, getOverdueCards(2), 2)
	if err != nil {
		t.Fatal(err)
	}
	if gotInterleave.Load[0] != 2 || gotInterleave.Seen != 3 {
		t.Errorf("50%% backlog interleaving = (Load:%d Seen:%d), want (2, 3)", gotInterleave.Load[0], gotInterleave.Seen)
	}

	runSameDay := newTestSimulation(1)
	runSameDay.By = sameDayNewScheduler{fakeScheduler: fakeScheduler{placed: nil}}
	runSameDay.Recalls = func(Card, time.Time) float64 { return 0 }
	gotSameDay, err := runSameDay.Run(t.Context(), getTestNow(), getRetentionSettings(10, 10), nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if gotSameDay.Load[0] != MostShowings || gotSameDay.Reviewed[0] != 1 {
		t.Errorf("same-day new card = (Load:%d Reviewed:%d), want (%d, 1)", gotSameDay.Load[0], gotSameDay.Reviewed[0], MostShowings)
	}

	runForget := newTestSimulation(3)
	runForget.Recalls = func(Card, time.Time) float64 { return 0 }
	gotForget, err := runForget.Run(t.Context(), getTestNow(), getRetentionSettings(0, 10), getOverdueCards(1), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotForget.Load, []int{MostShowings, MostShowings, MostShowings}) {
		t.Errorf("requeued forgotten card Load = %v, want [%d %d %d]", gotForget.Load, MostShowings, MostShowings, MostShowings)
	}

	runCarry := newTestSimulation(2)
	runCarry.Recalls = func(Card, time.Time) float64 { return 0 }
	pCarry := getRetentionSettings(0, 2)
	pCarry.IsEveryShowingCharged = true
	gotCarry, err := runCarry.Run(t.Context(), getTestNow(), pCarry, getOverdueCards(1), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotCarry.Load, []int{2, 2}) || !slices.Equal(gotCarry.Backlog, []int{1, 1}) || gotCarry.Clears != NeverClears {
		t.Errorf("carryover again = (Load:%v Backlog:%v Clears:%d), want ([2 2], [1 1], %d)",
			gotCarry.Load, gotCarry.Backlog, gotCarry.Clears, NeverClears)
	}

	gotElapsed, err := newTestSimulation(2).Run(t.Context(), getTestNow(), getRetentionSettings(0, 2), getOverdueCards(3), 0)
	if err != nil {
		t.Fatal(err)
	}
	if gotElapsed.MinutesADay != 1.5 || gotElapsed.ReviewsADay != 1.5 {
		t.Errorf("2-day elapsed average = (M:%v R:%v), want (1.5, 1.5)", gotElapsed.MinutesADay, gotElapsed.ReviewsADay)
	}
}
