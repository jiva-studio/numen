package refresh_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/usecase/refresh"
)

const taskID = "saved-search-refresh:" + string(testVault)

func addGalesNote(w *world) {
	w.vault.WriteFile(galesPath, formatSearchNote(galesID, galesQuery))
}

func TestRunDueDeletesTheCacheOfARemovedSearch(t *testing.T) {
	w := newWorld(t, 0)
	addGalesNote(w)
	w.runDueSearches(t)
	if !w.hasRecord(t, galesID+".json") {
		t.Fatal("no cache for the gales")
	}

	w.vault.Remove(galesPath)
	w.runDueSearches(t)

	if w.hasRecord(t, galesID+".json") || !w.hasRecord(t, stormsID+".json") {
		t.Error("want the cache of the removed search deleted and the other kept")
	}
}

func TestRunDueDeletesTheCacheOfANoteThatIsNoLongerASearch(t *testing.T) {
	w := newWorld(t, 0)
	addGalesNote(w)
	w.runDueSearches(t)
	if !w.hasRecord(t, galesID+".json") {
		t.Fatal("no cache for the gales")
	}

	w.vault.WriteFile(galesPath, "---\nid: "+galesID+"\n---\nThe gales of 1911.\n")
	w.runDueSearches(t)

	if w.hasRecord(t, galesID+".json") {
		t.Error("want the cache of a note that is no longer a saved search deleted")
	}
}

func TestRunDueReportsATaskAndFinishesIt(t *testing.T) {
	w := newWorld(t, 0)
	addGalesNote(w)

	w.runDueSearches(t)

	reports := w.tasks.ListReports()
	if len(reports) == 0 {
		t.Fatal("no task reported")
	}
	first, last := reports[0], reports[len(reports)-1]
	if first.ID != taskID || first.Title != "task.refresh" || first.TotalCount != 2 || first.CompletedCount != 0 {
		t.Errorf("first report = %+v, want the refresh of two searches", first)
	}
	if last.CompletedCount != 2 || last.FailureReason != "" {
		t.Errorf("last report = %+v, want both completed", last)
	}
	if got := w.tasks.ListFinished(); len(got) != 1 || got[0] != taskID {
		t.Errorf("finished = %v, want the refresh task once", got)
	}
}

func TestRunDueReportsNoTaskWhenNothingIsDue(t *testing.T) {
	w := newWorld(t, 0)
	w.runDueSearches(t)
	reports := len(w.tasks.ListReports())
	if reports == 0 {
		t.Fatal("no task reported for the first run")
	}

	w.runDueSearches(t)

	if got := len(w.tasks.ListReports()); got != reports {
		t.Errorf("%d reports with nothing due, want none", got-reports)
	}
}

func TestOneFailingSearchDoesNotStopTheOthers(t *testing.T) {
	w := newWorld(t, 0)
	addGalesNote(w)
	w.vault.SetReadError(galesPath, errors.New("the disk is busy"))

	if err := w.batch.RunDue(t.Context(), testVault); err != nil {
		t.Logf("RunDue = %v", err)
	}

	if record := w.readRecord(t, stormsID); len(record.Results) != 2 {
		t.Errorf("record = %+v, want the storms computed after the gales failed", record)
	}
	reports := w.tasks.ListReports()
	if len(reports) == 0 || reports[len(reports)-1].FailureReason != "error.notRefreshed" {
		t.Errorf("reports = %+v, want the failure in the task", reports)
	}
	if got := w.tasks.ListFinished(); len(got) != 0 {
		t.Errorf("finished = %v, want the failed refresh to stay visible", got)
	}
}

func TestSuccessfulRefreshClearsTheFailedTask(t *testing.T) {
	w := newWorld(t, 0)
	w.vault.SetReadError(stormsPath, errors.New("the disk is busy"))
	if err := w.batch.RunDue(t.Context(), testVault); err == nil {
		t.Fatal("the first refresh succeeded")
	}
	reports := w.tasks.ListReports()
	failed := reports[len(reports)-1]
	if failed.FailureReason != "error.notRefreshed" || failed.Params["paths"] != stormsPath {
		t.Fatalf("failed task = %+v", failed)
	}
	w.vault.SetReadError(stormsPath, nil)
	w.runDueSearches(t)
	if got := w.tasks.ListFinished(); len(got) != 1 || got[0] != failed.ID {
		t.Fatalf("finished = %v, want only %q after recovery", got, failed.ID)
	}
}

func TestManualRecoveryClearsOnlyTheSearchThatRecovered(t *testing.T) {
	w := newWorld(t, 0)
	addGalesNote(w)
	for _, path := range []string{stormsPath, galesPath} {
		w.vault.SetReadError(path, errors.New("the disk is busy"))
	}
	if err := w.batch.RunDue(t.Context(), testVault); err == nil {
		t.Fatal("the first refresh succeeded")
	}
	w.vault.SetReadError(stormsPath, nil)
	if _, err := w.interactive.RunNow(t.Context(), testVault, stormsPath); err != nil {
		t.Fatal(err)
	}
	reports := w.tasks.ListReports()
	last := reports[len(reports)-1]
	if last.ID != taskID || last.Params["paths"] != galesPath || len(w.tasks.ListFinished()) != 0 {
		t.Fatalf("after manual recovery: %+v, finished %v", last, w.tasks.ListFinished())
	}
	w.vault.Remove(galesPath)
	w.runDueSearches(t)
	if got := w.tasks.ListFinished(); len(got) != 1 || got[0] != taskID {
		t.Fatalf("finished = %v, want the error cleared after removing the last failed search", got)
	}
}

func TestProblemsInTheSearchResultKeepTheTaskUntilAValidRun(t *testing.T) {
	w := newWorld(t, 0)
	w.vault.WriteFile(stormsPath, formatSearchNote(stormsID, brokenQuery))
	w.runDueSearches(t)
	first := w.tasks.ListReports()
	if first[len(first)-1].FailureReason != "error.notRefreshed" {
		t.Fatalf("first failure = %+v", first)
	}
	w.runDueSearches(t)
	reports := w.tasks.ListReports()
	last := reports[len(reports)-1]
	if len(reports) <= len(first) || last.ID != taskID || last.FailureReason != "error.notRefreshed" || last.Params["paths"] != stormsPath {
		t.Fatalf("failed task = %+v", last)
	}
	if got := w.tasks.ListFinished(); len(got) != 0 {
		t.Fatalf("finished on a repeated failure: %v", got)
	}
	w.vault.WriteFile(stormsPath, formatSearchNote(stormsID, stormsQuery))
	if _, err := w.interactive.RunNow(t.Context(), testVault, stormsPath); err != nil {
		t.Fatal(err)
	}
	if got := w.tasks.ListFinished(); len(got) != 1 || got[0] != taskID {
		t.Fatalf("finished after repair = %v", got)
	}
}

func TestTheRefreshTasksOfTwoVaultsRecoverIndependently(t *testing.T) {
	first, second := newWorld(t, 0), newWorld(t, 0)
	const other domain.VaultID = "other-vault"
	openFirst, openSecond := first.getOpener(t), second.getOpener(t)
	batch, interactive, _ := refresh.New(refresh.Dependencies{
		Open: func(id domain.VaultID) refresh.Vault {
			if id == other {
				return openSecond(testVault)
			}
			return openFirst(id)
		},
		Tasks: first.tasks, Log: slog.Default(), Timer: first.clock,
	}, first.getSettings, first.clock)
	first.vault.SetReadError(stormsPath, errors.New("first disk busy"))
	second.vault.SetReadError(stormsPath, errors.New("second disk busy"))
	for _, id := range []domain.VaultID{testVault, other} {
		if err := batch.RunDue(t.Context(), id); err == nil {
			t.Fatalf("refresh of %q succeeded", id)
		}
	}
	reports := first.tasks.ListReports()
	last := reports[len(reports)-1]
	if last.ID == taskID || last.FailureReason == "" || last.Params["paths"] != stormsPath {
		t.Fatalf("second task = %+v", last)
	}
	first.vault.SetReadError(stormsPath, nil)
	if _, err := interactive.RunNow(t.Context(), testVault, stormsPath); err != nil {
		t.Fatal(err)
	}
	if got := first.tasks.ListFinished(); len(got) != 1 || got[0] != taskID {
		t.Fatalf("finished = %v, want only the first vault", got)
	}
	second.vault.Remove(stormsPath)
	if err := batch.RunDue(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	if got := first.tasks.ListFinished(); len(got) != 2 || got[1] != last.ID {
		t.Fatalf("finished = %v, want both vaults", got)
	}
}

func TestCanceledRefreshDoesNotReportFailure(t *testing.T) {
	w := newWorld(t, 0)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w.host.setHook(cancel)
	if err := w.batch.RunDue(ctx, testVault); !errors.Is(err, context.Canceled) {
		t.Fatalf("RunDue = %v", err)
	}
	for _, report := range w.tasks.ListReports() {
		if report.FailureReason != "" {
			t.Fatalf("canceled task = %+v", report)
		}
	}
	if got := w.tasks.ListFinished(); len(got) != 1 || got[0] != taskID {
		t.Fatalf("finished = %v", got)
	}
}

func TestCanceledRetryKeepsThePreviousFailure(t *testing.T) {
	w := newWorld(t, 0)
	w.host.setFailure(errors.New("search stopped"))
	if err := w.batch.RunDue(t.Context(), testVault); err == nil {
		t.Fatal("the first refresh succeeded")
	}
	w.host.setFailure(nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w.host.setHook(cancel)
	if err := w.batch.RunDue(ctx, testVault); !errors.Is(err, context.Canceled) {
		t.Fatalf("retry = %v", err)
	}
	reports := w.tasks.ListReports()
	last := reports[len(reports)-1]
	if last.ID != taskID || last.FailureReason != "error.notRefreshed" || last.Params["paths"] != stormsPath {
		t.Fatalf("task after canceled retry = %+v", last)
	}
	if got := w.tasks.ListFinished(); len(got) != 0 {
		t.Fatalf("finished = %v, want the previous failure retained", got)
	}
}

func TestRunsOfOneVaultDoNotOverlap(t *testing.T) {
	w := newWorld(t, 0)
	addGalesNote(w)
	both := make(chan struct{})
	var once sync.Once
	w.host.setHook(func() {
		if w.host.getActiveCount() > 1 {
			once.Do(func() { close(both) })
		}
		select {
		case <-both:
		case <-time.After(200 * time.Millisecond):
		}
	})

	var group sync.WaitGroup
	for _, notePath := range []string{stormsPath, galesPath} {
		group.Go(func() {
			if _, err := w.interactive.RunNow(t.Context(), testVault, notePath); err != nil {
				t.Errorf("RunNow(%s) = %v", notePath, err)
			}
		})
	}
	group.Go(func() {
		if err := w.batch.RunDue(t.Context(), testVault); err != nil {
			t.Errorf("RunDue = %v", err)
		}
	})
	group.Wait()

	if got := w.host.getMaxActive(); got != 1 {
		t.Errorf("%d searches of one vault ran at once, want 1", got)
	}
}

func TestWatchReportsTheStartAndTheWriteOfARun(t *testing.T) {
	w := newWorld(t, 0)
	changes, stop := w.view.Watch(testVault, stormsPath)
	defer stop()

	done := make(chan error, 1)
	go func() {
		_, err := w.interactive.RunNow(t.Context(), testVault, stormsPath)
		done <- err
	}()

	start := receiveChange(t, changes)
	write := receiveChange(t, changes)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !start.IsRunning {
		t.Errorf("first change = %+v, want the start of the run", start)
	}
	if write.IsRunning || !write.ComputedAt.Equal(getStartTime()) {
		t.Errorf("second change = %+v, want the write computed now", write)
	}
}

func TestWatchOfAnotherNoteReceivesNothing(t *testing.T) {
	w := newWorld(t, 0)
	addGalesNote(w)
	changes, stop := w.view.Watch(testVault, galesPath)
	defer stop()

	w.runNow(t, stormsPath)

	select {
	case change := <-changes:
		t.Errorf("change = %+v for a run of another note, want none", change)
	default:
	}
}

func TestWatchReceivesNothingAfterItStops(t *testing.T) {
	w := newWorld(t, 0)
	changes, stop := w.view.Watch(testVault, stormsPath)

	stop()
	w.runNow(t, stormsPath)

	select {
	case change, isOpen := <-changes:
		if isOpen {
			t.Errorf("change = %+v after the watch stopped, want none", change)
		}
	default:
	}
}

func receiveChange(t *testing.T, changes <-chan refresh.Change) refresh.Change {
	t.Helper()
	select {
	case change := <-changes:
		return change
	case <-time.After(5 * time.Second):
		t.Fatal("no change within 5 seconds")
		return refresh.Change{}
	}
}
