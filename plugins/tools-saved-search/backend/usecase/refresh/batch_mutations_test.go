package refresh

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
)

func TestMarkStaleErrorPathsAndContinue(t *testing.T) {
	t.Run("list paths error", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		wantErr := errors.New("list failed")
		rig.notes.listErr = wantErr
		if err := rig.batch.MarkStale(t.Context(), unitVault); !errors.Is(err, wantErr) {
			t.Errorf("MarkStale err = %v, want %v", err, wantErr)
		}
	})

	t.Run("store read error", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		wantErr := errors.New("store read failed")
		rig.store.readErr = wantErr
		if err := rig.batch.MarkStale(t.Context(), unitVault); !errors.Is(err, wantErr) {
			t.Errorf("MarkStale err = %v, want %v", err, wantErr)
		}
	})

	t.Run("skips uncached search and still marks later cached search stale", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.setSearchNote(unitPathB, unitIDB, unitQueryB)
		recB := newEmptyRecord(unitPathB)
		recB.QueryHash = resultcache.HashText(unitQueryB)
		recB.ComputedAt = getUnitTime().Add(-time.Minute)
		rig.setRecord(unitIDB+".json", recB)

		if err := rig.batch.MarkStale(t.Context(), unitVault); err != nil {
			t.Fatal(err)
		}
		gotB, ok := rig.readRecord(unitIDB + ".json")
		if !ok || gotB.StaleSince == nil {
			t.Errorf("record B = (%+v, %v), want StaleSince set", gotB, ok)
		}
	})

	t.Run("store write error", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		recA := newEmptyRecord(unitPathA)
		recA.QueryHash = resultcache.HashText(unitQueryA)
		recA.ComputedAt = getUnitTime().Add(-time.Minute)
		rig.setRecord(unitIDA+".json", recA)
		wantErr := errors.New("store write failed")
		rig.store.writeErr = wantErr

		if err := rig.batch.MarkStale(t.Context(), unitVault); !errors.Is(err, wantErr) {
			t.Errorf("MarkStale err = %v, want %v", err, wantErr)
		}
	})
}

func TestRunDueLockListDeleteAndSortPaths(t *testing.T) {
	t.Run("lockBatch error", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		unlock, err := rig.locks.lockBatch(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := rig.batch.RunDue(ctx, unitVault); !errors.Is(err, context.Canceled) {
			t.Errorf("RunDue err = %v, want context.Canceled", err)
		}
	})

	t.Run("lockBackground error", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		unlock, err := rig.locks.lockInteractive(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := rig.batch.listDueSearches(ctx, unitVault, rig.batch.open(unitVault)); !errors.Is(err, context.Canceled) {
			t.Errorf("listDueSearches = %v, want context.Canceled", err)
		}
		if err := rig.batch.RunDue(ctx, unitVault); !errors.Is(err, context.Canceled) {
			t.Errorf("RunDue err = %v, want context.Canceled", err)
		}
	})

	t.Run("listSearches errors", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		wantErr := errors.New("list paths failed")
		rig.notes.listErr = wantErr
		if err := rig.batch.RunDue(t.Context(), unitVault); !errors.Is(err, wantErr) {
			t.Errorf("RunDue err = %v, want %v", err, wantErr)
		}

		rig.notes.listErr = nil
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		lookupErr := errors.New("lookup failed")
		rig.lookup.err = lookupErr
		if err := rig.batch.RunDue(t.Context(), unitVault); !errors.Is(err, lookupErr) {
			t.Errorf("RunDue err = %v, want %v", err, lookupErr)
		}
	})

	t.Run("deleteOtherFiles errors and keeps non-json files", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.store.files["keep.txt"] = []byte("text")
		rig.store.files["orphan.json"] = []byte("{}")

		listErr := errors.New("store list failed")
		rig.store.listErr = listErr
		if err := rig.batch.RunDue(t.Context(), unitVault); !errors.Is(err, listErr) {
			t.Errorf("RunDue(listErr) = %v, want %v", err, listErr)
		}
		rig.store.listErr = nil

		delErr := errors.New("store delete failed")
		rig.store.deleteErr = delErr
		if err := rig.batch.RunDue(t.Context(), unitVault); !errors.Is(err, delErr) {
			t.Errorf("RunDue(delErr) = %v, want %v", err, delErr)
		}
		rig.store.deleteErr = nil

		if err := rig.batch.RunDue(t.Context(), unitVault); err != nil {
			t.Fatal(err)
		}
		if _, exists := rig.store.files["keep.txt"]; !exists {
			t.Error("non-json file keep.txt was deleted")
		}
		if _, exists := rig.store.files["orphan.json"]; exists {
			t.Error("orphan.json was not deleted")
		}
	})

	t.Run("sorts paths from ListPathsOfType", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.setSearchNote(unitPathB, unitIDB, unitQueryB)
		rig.notes.listOut = []string{unitPathB, unitPathA}

		if err := rig.batch.RunDue(t.Context(), unitVault); err != nil {
			t.Fatal(err)
		}
		if len(rig.search.started) != 2 || rig.search.started[0].Query != unitQueryA || rig.search.started[1].Query != unitQueryB {
			t.Errorf("started = %+v, want A before B", rig.search.started)
		}
	})
}

func TestRunNowBegunEndsWatcherWhenLockFails(t *testing.T) {
	rig := newFakeRig(t, 0)
	rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
	unlock, err := rig.locks.lockInteractive(t.Context(), unitVault)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = rig.interactive.RunNow(ctx, unitVault, unitPathA)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RunNow err = %v, want context.Canceled", err)
	}
	if rig.view.IsRunning(unitVault, unitPathA) {
		t.Error("IsRunning = true after RunNow failed to acquire lock, want false")
	}
}

func TestListDueSearchesWatchedPriorityAndCheckDueSearchBranches(t *testing.T) {
	rig := newFakeRig(t, 10)
	rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
	rig.setSearchNote(unitPathB, unitIDB, unitQueryB)
	rig.setSearchNote(unitPathC, unitIDC, unitQueryC)
	// C is fresh (not due) and watched; B is due and watched; A is due and unwatched.
	freshC := newEmptyRecord(unitPathC)
	freshC.QueryHash = resultcache.HashText(unitQueryC)
	freshC.ComputedAt = getUnitTime()
	rig.setRecord(unitIDC+".json", freshC)

	_, stopB := rig.view.Watch(unitVault, unitPathB)
	defer stopB()
	_, stopC := rig.view.Watch(unitVault, unitPathC)
	defer stopC()

	if err := rig.batch.RunDue(t.Context(), unitVault); err != nil {
		t.Fatal(err)
	}
	if len(rig.search.started) != 2 || rig.search.started[0].Query != unitQueryB || rig.search.started[1].Query != unitQueryA {
		t.Errorf("started = %+v, want watched due B before unwatched due A, and fresh watched C skipped", rig.search.started)
	}

	// Direct checkDueSearch branches.
	v := rig.batch.open(unitVault)
	settings := rig.settings
	now := getNow(rig.clock)

	// Fresh watched search returns isDue=false, isWatched=true.
	gotFresh := checkDueSearch(t.Context(), v, search{path: unitPathC, name: unitIDC + ".json"}, rig.watchers.isWatched(watchKey{vault: unitVault, path: unitPathC}), settings, now)
	if gotFresh.isDue || !gotFresh.isWatched {
		t.Errorf("checkDueSearch(fresh watched) = %+v, want isDue=false isWatched=true", gotFresh)
	}

	// Notes.Read error returns isDue=true.
	rig.notes.readErrs[unitPathA] = errors.New("read failed")
	delete(rig.store.files, unitIDA+".json")
	gotReadErr := checkDueSearch(t.Context(), v, search{path: unitPathA, name: unitIDA + ".json"}, rig.watchers.isWatched(watchKey{vault: unitVault, path: unitPathA}), settings, now)
	if !gotReadErr.isDue || gotReadErr.isNew {
		t.Errorf("checkDueSearch(readErr) = %+v, want due without a known first run", gotReadErr)
	}
	delete(rig.notes.readErrs, unitPathA)

	// Store.Read error returns isDue=true.
	rig.store.readErr = errors.New("store failed")
	gotStoreErr := checkDueSearch(t.Context(), v, search{path: unitPathA, name: unitIDA + ".json"}, rig.watchers.isWatched(watchKey{vault: unitVault, path: unitPathA}), settings, now)
	if !gotStoreErr.isDue || gotStoreErr.isNew {
		t.Errorf("checkDueSearch(storeErr) = %+v, want due without a known first run", gotStoreErr)
	}
	rig.store.readErr = nil

	// Uncached search returns isDue=true, isNew=true.
	delete(rig.store.files, unitIDA+".json")
	gotUncached := checkDueSearch(t.Context(), v, search{path: unitPathA, name: unitIDA + ".json"}, rig.watchers.isWatched(watchKey{vault: unitVault, path: unitPathA}), settings, now)
	if !gotUncached.isDue || !gotUncached.isNew {
		t.Errorf("checkDueSearch(uncached) = %+v, want isDue=true isNew=true", gotUncached)
	}

	// Record with zero ComputedAt returns isNew=true.
	zeroRec := newEmptyRecord(unitPathA)
	zeroRec.QueryHash = resultcache.HashText(unitQueryA)
	rig.setRecord(unitIDA+".json", zeroRec)
	gotZero := checkDueSearch(t.Context(), v, search{path: unitPathA, name: unitIDA + ".json"}, rig.watchers.isWatched(watchKey{vault: unitVault, path: unitPathA}), settings, now)
	if !gotZero.isNew || gotZero.isDue {
		t.Errorf("checkDueSearch(zero ComputedAt) = %+v, want new and fresh", gotZero)
	}
}

func TestScheduleWakeAtSelectionAndTimerFires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := getUnitTime()
		rig := newFakeRig(t, 10)
		defer rig.timers.set(unitVault, 0, nil)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.setSearchNote(unitPathB, unitIDB, unitQueryB)

		// A is stale with 10m cooldown (runAt = now+10m); B is fresh (runAt = 0).
		staleA := newEmptyRecord(unitPathA)
		staleA.QueryHash = resultcache.HashText(unitQueryA)
		staleA.ComputedAt = now
		staleTime := now
		staleA.StaleSince = &staleTime
		rig.setRecord(unitIDA+".json", staleA)

		freshB := newEmptyRecord(unitPathB)
		freshB.QueryHash = resultcache.HashText(unitQueryB)
		freshB.ComputedAt = now
		rig.setRecord(unitIDB+".json", freshB)

		if err := rig.batch.RunDue(t.Context(), unitVault); err != nil {
			t.Fatal(err)
		}
		rig.timers.mu.Lock()
		hasTimer := rig.timers.timers[unitVault] != nil
		rig.timers.mu.Unlock()
		if !hasTimer {
			t.Fatal("expected timer scheduled when stale search waits before fresh search")
		}

		// Clearing all waits stops the timer.
		rig.batch.schedule(t.Context(), unitVault, time.Time{})
		rig.timers.mu.Lock()
		stillHasTimer := rig.timers.timers[unitVault] != nil
		rig.timers.mu.Unlock()
		if stillHasTimer {
			t.Fatal("expected timer cleared when wakeAt is zero")
		}

		// Now make B watched and stale at now-1s so B's runAt (now+1s) is earlier than A's (now+10m).
		_, stopB := rig.view.Watch(unitVault, unitPathB)
		defer stopB()
		staleBTime := now.Add(-time.Second)
		freshB.ComputedAt = now.Add(-time.Minute)
		freshB.StaleSince = &staleBTime
		rig.setRecord(unitIDB+".json", freshB)

		logged := make(chan string, 1)
		rig.log.onDebug = func(msg string) {
			select {
			case logged <- msg:
			default:
			}
		}

		if err := rig.batch.RunDue(t.Context(), unitVault); err != nil {
			t.Fatal(err)
		}
		// Cause the timer's RunDue call to fail so its debug log proves the callback ran.
		rig.notes.mu.Lock()
		rig.notes.listErr = errors.New("timer run failed")
		rig.notes.mu.Unlock()

		select {
		case msg := <-logged:
			if msg != "saved search: run the due searches at the end of the cooldown" {
				t.Errorf("timer log = %q, want cooldown debug message", msg)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timer did not fire for earlier watched wakeAt")
		}
	})
}

func TestRunBatchErrorsCancellationAndRunQueuedSearch(t *testing.T) {
	t.Run("search error is wrapped with %w and dequeues failed search", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		wantErr := errors.New("boom")
		rig.search.startErr = wantErr

		err := rig.batch.RunDue(t.Context(), unitVault)
		if !errors.Is(err, wantErr) {
			t.Errorf("RunDue err = %v, want wrapped %v", err, wantErr)
		}
		last := rig.tasks.reports[len(rig.tasks.reports)-1]
		if last.FailureReason != "error.notRefreshed" || last.Params["paths"] != unitPathA {
			t.Errorf("last task = %+v, want the failed search path", last)
		}
		if got := rig.log.getMessages(); !slices.Contains(got, "saved search: run a due search") {
			t.Errorf("logs = %v, want the warning about the failed search", got)
		}
		if rig.view.IsRunning(unitVault, unitPathA) {
			t.Error("IsRunning = true after failed batch search, want dequeued")
		}
	})

	t.Run("ReportTask and FinishTask errors are returned", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		reportErr := errors.New("report failed")
		finishErr := errors.New("finish failed")
		rig.tasks.reportErrAt = 2
		rig.tasks.reportErr = reportErr
		rig.tasks.finishErr = finishErr

		err := rig.batch.RunDue(t.Context(), unitVault)
		if !errors.Is(err, reportErr) || !errors.Is(err, finishErr) {
			t.Errorf("RunDue err = %v, want both reportErr and finishErr", err)
		}
	})

	t.Run("canceled context stops batch mid-way", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.setSearchNote(unitPathB, unitIDB, unitQueryB)
		ctx, cancel := context.WithCancel(t.Context())
		rig.search.onStart = func(_ context.Context, _ host.SearchStart) (string, error) {
			cancel()
			return "s-1", nil
		}

		err := rig.batch.RunDue(ctx, unitVault)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("RunDue err = %v, want context.Canceled", err)
		}
		if len(rig.search.started) != 1 {
			t.Errorf("started = %d, want 1 before cancellation", len(rig.search.started))
		}
	})

	t.Run("runQueuedSearch lock error, no-longer-due skip, and canceled yield", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		v := rig.batch.open(unitVault)
		one := search{path: unitPathA, name: unitIDA + ".json"}

		// lockBackground error returns (false, err).
		unlock, err := rig.locks.lockInteractive(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		isYielded, err := rig.batch.runQueuedSearch(ctx, unitVault, v, one)
		unlock()
		if isYielded || !errors.Is(err, context.Canceled) {
			t.Errorf("runQueuedSearch(lock err) = (%v, %v), want (false, context.Canceled)", isYielded, err)
		}

		// No longer due skips search and dequeues key.
		if err := rig.batch.tasks.start(t.Context(), unitVault, 1); err != nil {
			t.Fatal(err)
		}
		fresh := newEmptyRecord(unitPathA)
		fresh.QueryHash = resultcache.HashText(unitQueryA)
		fresh.ComputedAt = getUnitTime()
		rig.setRecord(unitIDA+".json", fresh)
		rig.watchers.queue(watchKey{vault: unitVault, path: unitPathA})

		isYielded, err = rig.batch.runQueuedSearch(t.Context(), unitVault, v, one)
		if isYielded || err != nil {
			t.Errorf("runQueuedSearch(not due) = (%v, %v), want (false, nil)", isYielded, err)
		}
		if rig.view.IsRunning(unitVault, unitPathA) || len(rig.search.started) != 0 {
			t.Errorf("running=%v started=%d, want dequeued and no search", rig.view.IsRunning(unitVault, unitPathA), len(rig.search.started))
		}
		reports := rig.tasks.reports
		if len(reports) != 2 || reports[1].CompletedCount != 1 {
			t.Errorf("reports = %+v, want the fresh search counted as complete", reports)
		}
		if err := rig.batch.tasks.finish(t.Context(), unitVault); err != nil {
			t.Fatal(err)
		}

		// Canceled parent ctx with errYielded on runCtx does not report yielded.
		delete(rig.store.files, unitIDA+".json")
		parentCtx, cancelParent := context.WithCancel(t.Context())
		rig.search.onStart = func(_ context.Context, _ host.SearchStart) (string, error) {
			// Trigger errYielded on the background lock, then cancel parentCtx.
			rig.locks.mu.Lock()
			if lock := rig.locks.locks[unitVault]; lock != nil && lock.cancelBackground != nil {
				lock.cancelBackground(errYielded)
			}
			rig.locks.mu.Unlock()
			cancelParent()
			return "", context.Canceled
		}
		isYielded, err = rig.batch.runQueuedSearch(parentCtx, unitVault, v, one)
		if isYielded || err == nil {
			t.Errorf("runQueuedSearch(canceled+yielded) = (%v, %v), want (false, non-nil err)", isYielded, err)
		}
	})
}

func TestStartRunDueStartRunIfDueStartRunNowAndCheckQuery(t *testing.T) {
	t.Run("StartRunDue success and error logging", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.batch.StartRunDue(t.Context(), unitVault)
		rig.interactive.Wait()
		if len(rig.search.started) != 1 || len(rig.log.getMessages()) != 0 {
			t.Errorf("started=%d logs=%v, want 1 search and no logs", len(rig.search.started), rig.log.getMessages())
		}

		rig.notes.listErr = errors.New("list failed")
		rig.batch.StartRunDue(t.Context(), unitVault)
		rig.interactive.Wait()
		if msgs := rig.log.getMessages(); !slices.Contains(msgs, "saved search: run the due searches") {
			t.Errorf("logs = %v, want StartRunDue error log", msgs)
		}
	})

	t.Run("cancel stops a search started by the batch", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newFakeRig(t, 0)
			rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			rig.search.onGet = func(ctx context.Context, _ string, _ host.SearchRead, _ int) (host.SearchState, error) {
				<-ctx.Done()
				return host.SearchState{}, ctx.Err()
			}
			rig.batch.StartRunDue(ctx, unitVault)
			synctest.Wait()
			rig.batch.Cancel()
			synctest.Wait()
			if len(rig.search.deleted) != 1 {
				t.Error("the batch did not cancel the running search")
			}
			cancel()
			rig.interactive.Wait()
			if rig.view.IsRunning(unitVault, unitPathA) || len(rig.search.deleted) != 1 {
				t.Errorf("running = %v, removed = %v, want a finished run and its search removed", rig.view.IsRunning(unitVault, unitPathA), rig.search.deleted)
			}
		})
	})

	t.Run("StartRunIfDue due, not due, lock error, and search error", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)

		// Due: runs search.
		rig.interactive.StartRunIfDue(t.Context(), unitVault, unitPathA)
		rig.interactive.Wait()
		if len(rig.search.started) != 1 || len(rig.log.getMessages()) != 0 {
			t.Errorf("due: started=%d logs=%v, want 1 search and no logs", len(rig.search.started), rig.log.getMessages())
		}

		// Not due: skips search.
		rig.interactive.StartRunIfDue(t.Context(), unitVault, unitPathA)
		rig.interactive.Wait()
		if len(rig.search.started) != 1 {
			t.Errorf("not due: started=%d, want still 1", len(rig.search.started))
		}

		// Lock error: logs debug message.
		unlock, err := rig.locks.lockInteractive(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		rig.interactive.StartRunIfDue(ctx, unitVault, unitPathA)
		rig.interactive.Wait()
		unlock()
		if msgs := rig.log.getMessages(); !slices.Contains(msgs, "saved search: run an opened search") {
			t.Errorf("lock err logs = %v, want opened-search debug log", msgs)
		}

		// Search error when due: logs debug message.
		delete(rig.store.files, unitIDA+".json")
		rig.log.mu.Lock()
		rig.log.messages = nil
		rig.log.mu.Unlock()
		rig.search.startErr = errors.New("search failed")
		rig.interactive.StartRunIfDue(t.Context(), unitVault, unitPathA)
		rig.interactive.Wait()
		if msgs := rig.log.getMessages(); !slices.Contains(msgs, "saved search: run an opened search") {
			t.Errorf("search err logs = %v, want opened-search debug log", msgs)
		}
	})

	t.Run("StartRunNow marks running synchronously and logs error", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		unlock, err := rig.locks.lockInteractive(t.Context(), unitVault)
		if err != nil {
			t.Fatal(err)
		}
		rig.interactive.StartRunNow(t.Context(), unitVault, unitPathA)
		if !rig.view.IsRunning(unitVault, unitPathA) {
			t.Error("IsRunning = false immediately after StartRunNow while lock held")
		}
		unlock()
		rig.interactive.Wait()
		if len(rig.log.getMessages()) != 0 {
			t.Errorf("unexpected logs on success: %v", rig.log.getMessages())
		}

		rig.search.startErr = errors.New("edit run failed")
		rig.interactive.StartRunNow(t.Context(), unitVault, unitPathA)
		rig.interactive.Wait()
		if msgs := rig.log.getMessages(); !slices.Contains(msgs, "saved search: run an edited search") {
			t.Errorf("logs = %v, want edited-search debug log", msgs)
		}
	})

	t.Run("CheckQuery returns converted search problems", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.search.onCheck = func(_ context.Context, _ string) ([]host.SearchProblem, error) {
			return []host.SearchProblem{{Line: 1, Column: 4, Message: "bad syntax"}}, nil
		}
		problems, err := rig.interactive.CheckQuery(t.Context(), unitVault, "bad")
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) != 1 || problems[0].Message != "bad syntax" {
			t.Errorf("problems = %+v, want 1 problem", problems)
		}
		if len(rig.search.started) != 0 {
			t.Errorf("checks started searches: %+v", rig.search.started)
		}
	})
}

func TestTheBatchQueuesOnlyDueSearchesWithoutAGoodRun(t *testing.T) {
	rig := newFakeRig(t, 0)
	rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
	rig.setSearchNote(unitPathB, unitIDB, unitQueryB)
	rig.setSearchNote(unitPathC, unitIDC, unitQueryC)
	fresh := newEmptyRecord(unitPathA)
	fresh.QueryHash = resultcache.HashText(unitQueryA)
	rig.setRecord(unitIDA+".json", fresh)
	changed := newEmptyRecord(unitPathB)
	changed.QueryHash = resultcache.HashText(unitQueryA)
	changed.ComputedAt = getUnitTime()
	rig.setRecord(unitIDB+".json", changed)

	due, err := rig.batch.listDueSearches(t.Context(), unitVault, rig.batch.open(unitVault))
	if err != nil || len(due) != 2 || due[0].path != unitPathB || due[1].path != unitPathC {
		t.Fatalf("due = %v, err = %v, want the changed and uncached searches", due, err)
	}
	if rig.view.IsRunning(unitVault, unitPathA) || rig.view.IsRunning(unitVault, unitPathB) || !rig.view.IsRunning(unitVault, unitPathC) {
		t.Error("only the uncached search should be running before its turn")
	}
}

func TestTheBatchReturnsTheErrorFinishingARemovedSearch(t *testing.T) {
	rig := newFakeRig(t, 0)
	rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
	failure := errors.New("search unavailable")
	rig.search.startErr = failure
	if err := rig.batch.RunDue(t.Context(), unitVault); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	delete(rig.notes.files, unitPathA)
	rig.tasks.finishErr = errors.New("task list unavailable")
	if err := rig.batch.RunDue(t.Context(), unitVault); !errors.Is(err, rig.tasks.finishErr) {
		t.Errorf("RunDue = %v, want %v", err, rig.tasks.finishErr)
	}
}

func TestCheckQueryReturnsHostErrorsAndGivesCancellationPriority(t *testing.T) {
	rig := newFakeRig(t, 0)
	failure := errors.New("query checker unavailable")
	rig.search.onCheck = func(context.Context, string) ([]host.SearchProblem, error) {
		return nil, failure
	}
	if problems, err := rig.interactive.CheckQuery(t.Context(), unitVault, unitQueryA); !errors.Is(err, failure) || problems != nil {
		t.Errorf("CheckQuery = (%v, %v), want nil and %v", problems, err, failure)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if problems, err := rig.interactive.CheckQuery(ctx, unitVault, unitQueryA); !errors.Is(err, context.Canceled) || problems != nil {
		t.Errorf("CheckQuery = (%v, %v), want nil and cancellation", problems, err)
	}
}

func TestAReadFailureDoesNotQueueAFirstRun(t *testing.T) {
	rig := newFakeRig(t, 0)
	rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
	rig.store.readErr = errors.New("cache unavailable")
	due, err := rig.batch.listDueSearches(t.Context(), unitVault, rig.batch.open(unitVault))
	if err != nil || len(due) != 1 || due[0].path != unitPathA {
		t.Fatalf("due = %v, err = %v, want the search with the unreadable cache", due, err)
	}
	if rig.view.IsRunning(unitVault, unitPathA) {
		t.Error("the batch queued a first run without reading the cache")
	}
}

type delayedStop struct {
	*stopSignal
	release chan struct{}
}

func (s *delayedStop) done() <-chan struct{} {
	<-s.release
	return s.stopSignal.done()
}

func TestAnEmptyBatchWaitsForItsCancellationWatcherToExit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rig := newFakeRig(t, 0)
		stop := &delayedStop{stopSignal: &stopSignal{ch: make(chan struct{})}, release: make(chan struct{})}
		rig.batch.stop = stop
		rig.batch.StartRunDue(t.Context(), unitVault)
		done := make(chan struct{}, 1)
		go func() {
			rig.interactive.Wait()
			done <- struct{}{}
		}()
		synctest.Wait()
		if len(done) != 0 {
			t.Error("the batch finished while the cancellation watcher was still running")
		}
		close(stop.release)
		synctest.Wait()
		if len(done) == 0 {
			t.Error("the batch still waits for cancellation after finishing its work")
			rig.batch.Cancel()
		}
		<-done
	})
}

func TestTheFirstWaitSetsTheWakeTime(t *testing.T) {
	now := getUnitTime()
	if got := getEarlierTime(time.Time{}, now); !got.Equal(now) {
		t.Errorf("the first wait ends at %v, want %v", got, now)
	}
	if got := getEarlierTime(now, now.Add(time.Minute)); !got.Equal(now) {
		t.Errorf("a later wait moved the wake to %v", got)
	}
}

func TestReplacingTheTimerStopsTheOldWake(t *testing.T) {
	clock := &clocktest.Fake{}
	timers := newTimers(clock)
	var runs []string
	timers.set(unitVault, time.Second, func() { runs = append(runs, "old") })
	timers.set(unitVault, time.Nanosecond, func() { runs = append(runs, "new") })
	clock.Advance(time.Second)
	if !slices.Equal(runs, []string{"new"}) {
		t.Errorf("runs = %v, want only the new wake", runs)
	}
}
