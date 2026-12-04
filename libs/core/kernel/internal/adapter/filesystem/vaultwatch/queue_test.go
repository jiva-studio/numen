package vaultwatch

import (
	"fmt"
	"testing"
	"time"
)

// TestTheQueueDropsAtItsBoundAndSaysSo. A bound with an honest overflow is what
// keeps a checkout of a large repository from becoming memory the machine does
// not have.
func TestTheQueueDropsAtItsBoundAndReturnsSo(t *testing.T) {
	queue := newQueue(2)
	for i := range 5 {
		queue.put(event{path: fmt.Sprintf("Note%d.md", i)})
	}

	events, finished, isDone := queue.take()
	if !finished {
		t.Fatal("the queue was filled past its bound and did not say so")
	}
	if isDone {
		t.Error("the queue said the watcher had stopped")
	}
	if len(events) > 2 {
		t.Errorf("the queue held %d events, past its bound of 2", len(events))
	}

	if _, doneChan, _ := queue.take(); doneChan {
		t.Error("one overflow was reported twice")
	}
}

// An event the shared watch dropped before it reached the queue is an overflow as well.
func TestALossBeforeTheQueueIsReportedAsAnOverflow(t *testing.T) {
	queue := newQueue(4)
	queue.put(event{path: "Rivers.md"})
	<-queue.woke
	dropped := make(chan struct{}, 1)
	go forwardLoss(t.Context(), dropped, queue)

	dropped <- struct{}{}
	select {
	case <-queue.woke:
	case <-time.After(2 * time.Second):
		t.Fatal("the loss did not reach the queue")
	}

	events, finished, _ := queue.take()
	if !finished || len(events) != 0 {
		t.Errorf("after a loss the queue holds %d events and reports an overflow %v", len(events), finished)
	}
}
