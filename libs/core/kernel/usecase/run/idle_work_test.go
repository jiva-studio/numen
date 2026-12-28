package run

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func startWaitIdle(ctx context.Context, work *PluginWork) <-chan error {
	idle := make(chan error, 1)
	go func() { idle <- work.WaitIdle(ctx) }()
	synctest.Wait()
	return idle
}

func getIdleResult(idle <-chan error) (bool, error) {
	select {
	case err := <-idle:
		return true, err
	default:
		return false, nil
	}
}

func TestWaitIdleWaitsForAHeldLeaseAndForOneWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		work := NewPluginWork(&Lock{}, NewTasks(), nil)
		lease, err := work.EnqueueWork(t.Context(), "transcriber", true, nil)
		if err != nil {
			t.Fatal(err)
		}
		waits := make(chan *Lease, 1)
		go func() {
			next, err := work.EnqueueWork(t.Context(), "recognizer", false, nil)
			if err == nil {
				waits <- next
			}
		}()
		idle := startWaitIdle(t.Context(), work)

		lease.Release()
		synctest.Wait()
		if hasEnded, err := getIdleResult(idle); hasEnded {
			t.Fatalf("the wait for idle ended with %v while one plugin waited", err)
		}
		(<-waits).Release()
		synctest.Wait()
		if hasEnded, err := getIdleResult(idle); !hasEnded || err != nil {
			t.Fatalf("the wait for idle ended %v with %v after the last lease ended", hasEnded, err)
		}
	})
}

func TestClearingAPluginWithARunningTaskEndsTheWaitForIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		work := NewPluginWork(&Lock{}, NewTasks(), nil)
		work.ReportTask("transcriber", plugin.Task{ID: "a", Title: "Transcribing"})
		idle := startWaitIdle(t.Context(), work)

		work.ClearPlugin("transcriber")
		synctest.Wait()

		if hasEnded, err := getIdleResult(idle); !hasEnded || err != nil {
			t.Fatalf("the wait for idle ended %v with %v after its only plugin was cleared", hasEnded, err)
		}
	})
}

func TestCloseAfterWorkReturnsTheErrorOfTheIndexClose(t *testing.T) {
	stuck := errors.New("the index did not close")

	err := CloseAfterWork(t.Context(), NewPluginWork(&Lock{}, NewTasks(), nil), func() error { return stuck })()

	if !errors.Is(err, stuck) {
		t.Fatalf("close = %v, want %v", err, stuck)
	}
}

func TestCloseAfterWorkClosesTheIndexOnceTheLastTaskFinished(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		work := NewPluginWork(&Lock{}, NewTasks(), nil)
		work.ReportTask("org.example.ears", plugin.Task{ID: "talk", Title: "Transcribing"})
		isClosed := false
		finished := make(chan error, 1)
		go func() {
			finished <- CloseAfterWork(t.Context(), work, func() error {
				isClosed = true
				return nil
			})()
		}()
		synctest.Wait()
		if isClosed {
			t.Fatal("the index closed while a plugin task ran")
		}

		work.FinishTask("org.example.ears", "talk")
		synctest.Wait()

		if hasEnded, err := getIdleResult(finished); !hasEnded || err != nil || !isClosed {
			t.Fatalf("after the task finished: ended %v, error %v, index closed %v", hasEnded, err, isClosed)
		}
	})
}
