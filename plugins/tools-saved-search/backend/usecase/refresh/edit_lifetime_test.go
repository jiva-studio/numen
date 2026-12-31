package refresh

import "testing"

type recordedEdits struct {
	*edits
	lastRunID int
}

func (e *recordedEdits) cancelRun(key watchKey, id int) {
	e.lastRunID = id
	e.edits.cancelRun(key, id)
}

func TestClosingOneOfTwoWatchesKeepsTheRun(t *testing.T) {
	edits := &recordedEdits{edits: newEdits()}
	watches := &View{watches: newWatchers(), edits: edits}
	key := watchKey{vault: unitVault, path: unitPathA}
	_, stopFirst := watches.Watch(unitVault, unitPathA)
	_, stopSecond := watches.Watch(unitVault, unitPathA)
	run, end := edits.start(t.Context(), key, true)
	defer end()
	stopFirst()
	if edits.lastRunID != 0 {
		t.Errorf("the first watch targeted run %d while another watch was open", edits.lastRunID)
	}
	if run.Err() != nil {
		t.Errorf("the first watch canceled the run: %v", run.Err())
	}
	stopSecond()
	if run.Err() == nil {
		t.Error("the last watch did not cancel the run")
	}
}

func TestTheEndOfAnOldEditKeepsTheCurrentRun(t *testing.T) {
	edits := newEdits()
	key := watchKey{vault: unitVault, path: unitPathA}
	if got := edits.getRunID(key); got != 0 {
		t.Fatalf("run before the first edit = %d, want none", got)
	}
	first, endFirst := edits.start(t.Context(), key, true)
	firstID := edits.getRunID(key)
	second, endSecond := edits.start(t.Context(), key, true)
	defer endSecond()
	secondID := edits.getRunID(key)
	if firstID == 0 || secondID == 0 || secondID == firstID || first.Err() == nil {
		t.Fatalf("run ids = %d, %d and first error = %v, want distinct runs and cancellation", firstID, secondID, first.Err())
	}

	endFirst()
	edits.cancelRun(key, firstID)
	if got := edits.getRunID(key); got != secondID || second.Err() != nil {
		t.Fatalf("current run = %d, error = %v, want the second run", got, second.Err())
	}
	edits.cancelRun(key, secondID)
	if got := edits.getRunID(key); got != 0 || second.Err() == nil {
		t.Errorf("current run = %d, error = %v, want the second run canceled and forgotten", got, second.Err())
	}
}

func TestClosingTheLastWatchDoesNotCancelAQueryCheck(t *testing.T) {
	edits := newEdits()
	key := watchKey{vault: unitVault, path: unitPathA}
	check, end := edits.start(t.Context(), key, false)
	if got := edits.getRunID(key); got != 0 {
		t.Errorf("run while checking = %d, want none", got)
	}
	edits.cancelRun(key, 0)
	edits.cancelRun(key, edits.current[key].id)
	if check.Err() != nil {
		t.Errorf("the check ended when the watch closed: %v", check.Err())
	}
	end()
	if check.Err() == nil {
		t.Error("the context of the finished check is still live")
	}
	run, finish := edits.start(t.Context(), key, true)
	if got := edits.getRunID(key); got == 0 {
		t.Error("the finished check kept the next run from starting")
	}
	finish()
	if got := edits.getRunID(key); got != 0 || run.Err() == nil {
		t.Errorf("run after its end = %d, error = %v, want no run and a canceled context", got, run.Err())
	}
}
