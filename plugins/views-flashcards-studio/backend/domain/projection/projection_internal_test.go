package projection

import (
	"math"
	"slices"
	"testing"
)

func TestProjectionConstants(t *testing.T) {
	t.Parallel()
	if Ahead != 90 {
		t.Errorf("Ahead = %d, want 90", Ahead)
	}
	if LeastStability != 1.0/(24*60) {
		t.Errorf("LeastStability = %v, want %v", LeastStability, 1.0/(24*60))
	}
	if MostShowings != 8 {
		t.Errorf("MostShowings = %d, want 8", MostShowings)
	}
	if LongestLearning != 10*365 {
		t.Errorf("LongestLearning = %d, want 3650", LongestLearning)
	}
	if mostAnswers != 1000 {
		t.Errorf("mostAnswers = %d, want 1000", mostAnswers)
	}
	if Points != 25 {
		t.Errorf("Points = %d, want 25", Points)
	}
	if MostAhead != 5*365 {
		t.Errorf("MostAhead = %d, want 1825", MostAhead)
	}
	if LeastCeiling != 60 {
		t.Errorf("LeastCeiling = %d, want 60", LeastCeiling)
	}
	if MinutesInDay != 24*60 {
		t.Errorf("MinutesInDay = %d, want 1440", MinutesInDay)
	}
	if NeverClears != -1 || NeverLearns != -1 || LearnsUnasked != -2 {
		t.Errorf("sentinels = (%d, %d, %d), want (-1, -1, -2)", NeverClears, NeverLearns, LearnsUnasked)
	}
}

func TestCountAdmitted(t *testing.T) {
	t.Parallel()
	if got := (Projection{Admitted: nil}).CountAdmitted(); got != 0 {
		t.Errorf("CountAdmitted(nil) = %d, want 0", got)
	}
	if got := (Projection{Admitted: []bool{false, false}}).CountAdmitted(); got != 0 {
		t.Errorf("CountAdmitted(all false) = %d, want 0", got)
	}
	if got := (Projection{Admitted: []bool{true, false, true}}).CountAdmitted(); got != 2 {
		t.Errorf("CountAdmitted([true false true]) = %d, want 2", got)
	}
}

func TestMergeByDuePreservesOrderAndTies(t *testing.T) {
	t.Parallel()
	open := getTestOpen()
	cards := []Card{
		{Due: open.Add(oneDay), Last: open, Stability: 1, Difficulty: 1},
		{Due: open.Add(oneDay), Last: open, Stability: 1, Difficulty: 1},
		{Due: open.Add(3 * oneDay), Last: open, Stability: 1, Difficulty: 1},
		{Due: open.Add(2 * oneDay), Last: open, Stability: 1, Difficulty: 1},
		{Due: open.Add(4 * oneDay), Last: open, Stability: 1, Difficulty: 1},
	}
	got := mergeByDue(nil, []int{0, 2}, []int{1, 3, 4}, cards)
	want := []int{0, 1, 3, 2, 4}
	if !slices.Equal(got, want) {
		t.Errorf("mergeByDue = %v, want %v", got, want)
	}
}

func TestCompareByDueOrdersByAllTieBreakers(t *testing.T) {
	t.Parallel()
	open := getTestOpen()
	base := Card{Due: open.Add(2 * oneDay), Last: open, Stability: 2, Difficulty: 3}

	earlierDue := base
	earlierDue.Due = open.Add(oneDay)
	if got := compareByDue(earlierDue, base); got >= 0 {
		t.Errorf("compareByDue(earlierDue, base) = %d, want < 0", got)
	}
	if got := compareByDue(base, earlierDue); got <= 0 {
		t.Errorf("compareByDue(base, earlierDue) = %d, want > 0", got)
	}

	earlierLast := base
	earlierLast.Last = open.Add(-oneDay)
	if got := compareByDue(earlierLast, base); got >= 0 {
		t.Errorf("compareByDue(earlierLast, base) = %d, want < 0", got)
	}
	if got := compareByDue(base, earlierLast); got <= 0 {
		t.Errorf("compareByDue(base, earlierLast) = %d, want > 0", got)
	}

	lowerStability := base
	lowerStability.Stability = 1
	if got := compareByDue(lowerStability, base); got >= 0 {
		t.Errorf("compareByDue(lowerStability, base) = %d, want < 0", got)
	}
	if got := compareByDue(base, lowerStability); got <= 0 {
		t.Errorf("compareByDue(base, lowerStability) = %d, want > 0", got)
	}

	lowerDifficulty := base
	lowerDifficulty.Difficulty = 2
	if got := compareByDue(lowerDifficulty, base); got >= 0 {
		t.Errorf("compareByDue(lowerDifficulty, base) = %d, want < 0", got)
	}
	if got := compareByDue(base, lowerDifficulty); got <= 0 {
		t.Errorf("compareByDue(base, lowerDifficulty) = %d, want > 0", got)
	}

	if got := compareByDue(base, base); got != 0 {
		t.Errorf("compareByDue(base, base) = %d, want 0", got)
	}
}

func TestGetLearnedShare(t *testing.T) {
	t.Parallel()
	if got := getLearnedShare(0, 0); got != 1 {
		t.Errorf("getLearnedShare(0, 0) = %v, want 1", got)
	}
	if got := getLearnedShare(1, 2); got != 0.5 {
		t.Errorf("getLearnedShare(1, 2) = %v, want 0.5", got)
	}
}

func TestLearnedCountIntervalAndRetention(t *testing.T) {
	t.Parallel()
	open := getTestOpen()
	pos := open.Add(2 * oneDay)
	by := fakeScheduler{placed: nil}

	unlearned := Card{Due: open.Add(oneDay), Last: open, Reps: 1, Stability: 1, Phase: 2}
	learned := Card{Due: open.Add(4 * oneDay), Last: open, Reps: 2, Stability: 4, Phase: 2}
	cards := []Card{unlearned, learned}
	wantRecallTwo := (0.81 + math.Sqrt(0.9)) / 2

	pInterval := Settings{Rule: RuleInterval, Interval: 4, Retention: 0.9}
	lc := newLearnedCount(by, pInterval, cards, pos)
	if !lc.isCarried || lc.count != 1 {
		t.Fatalf("interval init = (carried:%v, count:%d), want (true, 1)", lc.isCarried, lc.count)
	}
	if stands, share := lc.countLearnedCards(cards, pos, 2, false); stands != 1 || share != 0 {
		t.Errorf("interval wanted=false = (%d, %v), want (1, 0)", stands, share)
	}
	if stands, share := lc.countLearnedCards(nil, pos, 0, true); stands != 1 || share != 0 {
		t.Errorf("interval reviewCards=0 = (%d, %v), want (1, 0)", stands, share)
	}
	if stands, share := lc.countLearnedCards(cards[:1], pos, 1, true); stands != 1 || math.Abs(share-0.81) > 1e-9 {
		t.Errorf("interval reviewCards=1 = (%d, %v), want (1, 0.81)", stands, share)
	}
	if stands, share := lc.countLearnedCards(cards, pos, 2, true); stands != 1 || math.Abs(share-wantRecallTwo) > 1e-9 {
		t.Errorf("interval reviewCards=2 = (%d, %v), want (1, %v)", stands, share, wantRecallTwo)
	}

	lc.countAnswer(0, learned, pos)
	if lc.count != 2 {
		t.Fatalf("after learning card 0, count = %d, want 2", lc.count)
	}
	lc.countAnswer(0, learned, pos)
	if lc.count != 2 {
		t.Fatalf("after re-answering learned card 0, count = %d, want 2", lc.count)
	}
	lc.countAnswer(1, unlearned, pos)
	if lc.count != 1 {
		t.Fatalf("after forgetting card 1, count = %d, want 1", lc.count)
	}
	lc.countBegunCards(unlearned, pos)
	if lc.count != 1 {
		t.Fatalf("after beginning unlearned card, count = %d, want 1", lc.count)
	}
	lc.countBegunCards(learned, pos)
	if lc.count != 2 {
		t.Fatalf("after beginning learned card, count = %d, want 2", lc.count)
	}

	pRetention := Settings{Rule: RuleRetention, Interval: 4, Retention: 0.9}
	rc := newLearnedCount(by, pRetention, cards, pos)
	if rc.isCarried || rc.count != 1 {
		t.Fatalf("retention init = (carried:%v, count:%d), want (false, 1)", rc.isCarried, rc.count)
	}
	rc.countAnswer(0, learned, pos)
	rc.countBegunCards(learned, pos)
	if len(rc.learned) != 0 || rc.count != 1 {
		t.Fatalf("retention ignored answer/begun = (len:%d, count:%d), want (0, 1)", len(rc.learned), rc.count)
	}
	if stands, share := rc.countLearnedCards(nil, pos, 0, true); stands != 0 || share != 0 {
		t.Errorf("retention reviewCards=0 = (%d, %v), want (0, 0)", stands, share)
	}
	if stands, share := rc.countLearnedCards(cards, pos, 2, false); stands != 1 || math.Abs(share-wantRecallTwo) > 1e-9 {
		t.Errorf("retention reviewCards=2 = (%d, %v), want (1, %v)", stands, share, wantRecallTwo)
	}
}

func TestCardIsDueForNewCardWithFutureDue(t *testing.T) {
	t.Parallel()
	open := getTestOpen()
	c := Card{Due: open.Add(5 * oneDay)}
	if !c.isDue(utcDays{}, open) {
		t.Error("a new card is always due")
	}
}

func TestSetNearestStepInteriorBoundaries(t *testing.T) {
	t.Parallel()
	if got := setNearestStep([]int{0, 2, 6, 10}, 5); !slices.Equal(got, []int{0, 2, 5, 10}) {
		t.Errorf("setNearestStep index 2 = %v, want [0 2 5 10]", got)
	}
	if got := setNearestStep([]int{0, 4, 8, 12}, 11); !slices.Equal(got, []int{0, 4, 11, 12}) {
		t.Errorf("setNearestStep near end = %v, want [0 4 11 12]", got)
	}
}
