package refresh

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
)

func TestCanceledSearchesDoNotAdvanceTheRefreshTask(t *testing.T) {
	rig := newFakeRig(t, 0)
	tasks := rig.batch.tasks
	ctx := t.Context()
	tasks.report(ctx, unitVault, unitPathA, resultcache.Record{}, nil)
	if err := tasks.start(ctx, unitVault, 1); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	tasks.advance(canceled, unitVault)
	tasks.report(canceled, unitVault, unitPathA, resultcache.Record{}, errors.New("search failed"))
	tasks.report(ctx, unitVault, unitPathA, resultcache.Record{}, context.Canceled)
	if err := tasks.finish(ctx, unitVault); err != nil {
		t.Fatal(err)
	}
	if len(rig.tasks.reports) != 1 || len(rig.tasks.finished) != 1 {
		t.Errorf("reports = %+v, finished = %v, want only the initial report and one finish", rig.tasks.reports, rig.tasks.finished)
	}
	tasks.report(ctx, unitVault, unitPathA, resultcache.Record{}, nil)
	tasks.advance(ctx, unitVault)
	if len(rig.tasks.reports) != 1 {
		t.Errorf("reports after finishing = %+v, want no more progress", rig.tasks.reports)
	}
}

func TestTheTaskWaitsForTheBatchToFinishBeforePublishingRecovery(t *testing.T) {
	rig := newFakeRig(t, 0)
	tasks := rig.runs.tasks
	ctx := t.Context()
	if err := tasks.start(ctx, unitVault, 2); err != nil {
		t.Fatal(err)
	}
	tasks.report(ctx, unitVault, unitPathA, resultcache.Record{}, errors.New("search failed"))
	if err := tasks.clear(ctx, unitVault, unitPathA); err != nil {
		t.Fatal(err)
	}
	if len(rig.tasks.finished) != 0 {
		t.Errorf("finished = %v, want the batch to stay active", rig.tasks.finished)
	}
	tasks.report(ctx, unitVault, unitPathB, resultcache.Record{}, errors.New("search failed"))
	if err := tasks.finish(ctx, unitVault); err != nil {
		t.Fatal(err)
	}
	reports := rig.tasks.reports
	if len(reports) != 4 || reports[3].Params["paths"] != unitPathB {
		t.Fatalf("reports = %+v, want only the second search to remain failed", reports)
	}
	if err := tasks.clear(ctx, unitVault, unitPathA); err != nil {
		t.Fatal(err)
	}
	if err := tasks.clearRemovedSearches(ctx, unitVault, []search{{path: unitPathB}}); err != nil {
		t.Fatal(err)
	}
	if len(rig.tasks.reports) != len(reports) {
		t.Errorf("reports = %+v, want no extra report while failures are unchanged", rig.tasks.reports)
	}
}

func TestTheBatchReportsFailuresForBackgroundRuns(t *testing.T) {
	rig := newFakeRig(t, 0)
	rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
	rig.search.startErr = errors.New("search failed")
	if err := rig.batch.RunDue(t.Context(), unitVault); !errors.Is(err, rig.search.startErr) {
		t.Fatal(err)
	}
	rig.search.startErr = nil
	one := rig.interactive.newInteractiveJob(unitVault, unitPathA)
	one.isBackground = true
	if _, err := rig.runs.run(t.Context(), one); err != nil {
		t.Fatal(err)
	}
	if len(rig.tasks.finished) != 0 {
		t.Errorf("finished = %v, want the failure left for the batch to clear", rig.tasks.finished)
	}
}
