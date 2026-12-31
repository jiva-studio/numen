package link

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
)

func TestTheSameAddressInAnotherVaultIsOtherWork(t *testing.T) {
	c := newClaims()
	physics := Link{Vault: "Physics", Key: "k1"}
	chemistry := Link{Vault: "Chemistry", Key: "k1"}

	if !c.claim(physics) || !c.claim(chemistry) {
		t.Fatal("a fetch of one address in a second vault waits for the first")
	}
	if c.claim(physics) {
		t.Error("a second fetch of one address in one vault is let run")
	}
	c.release(physics)
	if !c.claim(physics) {
		t.Error("a released fetch is still held")
	}
	c.release(physics)
	if err := c.waitClaim(t.Context(), physics); err != nil {
		t.Fatal(err)
	}
	if c.claim(physics) {
		t.Error("waitClaim did not record the running claim")
	}
	c.release(physics)
}

func TestCloseCancelsTheBackgroundWorkAndWaitsForIt(t *testing.T) {
	s := newStubbedLinks(t)
	started, isCanceled, release := make(chan struct{}), make(chan bool, 1), make(chan struct{})
	s.fetcher.onText = func(ctx context.Context) (fetch.Text, error) {
		close(started)
		select {
		case <-ctx.Done():
			isCanceled <- true
		case <-time.After(5 * time.Second):
			isCanceled <- false
		}
		<-release
		return fetch.Text{}, context.Canceled
	}
	s.StartFetch(t.Context(), Link{Path: "links/mill.md", Address: "https://example.com/", Key: "k1"})
	<-started

	closed := make(chan struct{})
	go func() {
		s.Close()
		close(closed)
	}()

	if !<-isCanceled {
		t.Error("Close did not cancel the fetch")
	}
	select {
	case <-closed:
		t.Error("Close returned before the fetch ended")
	default:
	}
	close(release)
	<-closed
}

func TestACanceledTaskIsFinished(t *testing.T) {
	s := newStubbedLinks(t)
	ctx, cancel := context.WithCancel(t.Context())
	s.reportTask(ctx, host.Task{ID: "t1"})
	cancel()

	s.endTask(ctx, host.Task{ID: "t1"}, context.Canceled)

	if tasks := s.queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("the tasks %+v are shown after the cancel", tasks)
	}
}

func TestAnErrorOfTheTaskListIsReported(t *testing.T) {
	s := newStubbedLinks(t)
	s.queue.SetError("ReportTask", errors.New("report failed"))
	s.queue.SetError("FinishTask", errors.New("finish failed"))

	s.reportTask(t.Context(), host.Task{ID: "t1"})
	s.endTask(t.Context(), host.Task{ID: "t1"}, nil)

	if got, want := s.takeFailures(), []string{"show the task t1", "finish the task t1"}; !slices.Equal(got, want) {
		t.Errorf("reported %q, want %q", got, want)
	}
}

func TestABackgroundErrorIsReportedUnlessTheRunWasCanceledOrAnotherRunFetches(t *testing.T) {
	s := newStubbedLinks(t)
	made := Link{Path: "links/mill.md"}
	boom := errors.New("the site is down")
	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	s.reportBackgroundError(t.Context(), "fetch the text of", made, nil)
	s.reportError("fetch the text of", nil)
	s.reportBackgroundError(canceled, "fetch the text of", made, boom)
	s.reportBackgroundError(t.Context(), "fetch the text of", made, ErrBeingFetched)
	if got := s.takeFailures(); len(got) != 0 {
		t.Errorf("reported %q, want nothing", got)
	}

	s.reportBackgroundError(t.Context(), "fetch the text of", made, boom)
	if got, want := s.takeFailures(), []string{"fetch the text of links/mill.md"}; !slices.Equal(got, want) {
		t.Errorf("reported %q, want %q", got, want)
	}
}
