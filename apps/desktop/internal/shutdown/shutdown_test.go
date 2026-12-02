package shutdown

import (
	"bytes"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestTheStepsRunInTheOrderTheyWereGiven(t *testing.T) {
	var ran []string
	mark := func(what string) func() { return func() { ran = append(ran, what) } }

	NewSequence(mark("page"), mark("agents"), mark("vault"), mark("under")).Run()

	if want := []string{"page", "agents", "vault", "under"}; !slices.Equal(ran, want) {
		t.Errorf("what the window let go of was %v", ran)
	}
}

// The application's shutdown and the return of the run it was made in both ask,
// and the window is release once.
func TestSequenceRun_RunsStepsOnce(t *testing.T) {
	times := 0
	steps := NewSequence(func() { times++ })

	steps.Run()
	steps.Run()
	steps.Run()

	if times != 1 {
		t.Errorf("the step ran %d times", times)
	}
}

// An ask that returned while a step was still running would be a run going on
// to close what that step has open.
func TestAskingWhileTheStepsRunWaitsForThem(t *testing.T) {
	running := make(chan struct{})
	target := make(chan struct{})
	steps := NewSequence(func() {
		close(running)
		<-target
	})

	go steps.Run()
	<-running

	returned := make(chan struct{})
	go func() {
		steps.Run()
		close(returned)
	}()

	select {
	case <-returned:
		t.Fatal("an ask arriving while the steps ran was answered before they were over")
	case <-time.After(300 * time.Millisecond):
	}

	close(target)
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("the ask was never answered")
	}
}

func TestEveryoneAskingAtOnceReleasesOnce(t *testing.T) {
	var mu sync.Mutex
	times := 0
	steps := NewSequence(func() {
		mu.Lock()
		defer mu.Unlock()
		times++
	})

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			steps.Run()
		})
	}
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	if times != 1 {
		t.Errorf("the step ran %d times", times)
	}
}

func TestEmptySequenceRunsWithoutError(t *testing.T) {
	NewSequence().Run()
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestReport(t *testing.T) {
	t.Run("nil error writes nothing", func(t *testing.T) {
		var buf bytes.Buffer
		Report("numen", &buf, "plugins", func() error { return nil })()
		if buf.Len() != 0 {
			t.Errorf("got %q, want empty output", buf.String())
		}
	})

	t.Run("error without label", func(t *testing.T) {
		var buf bytes.Buffer
		Report("numen", &buf, "", func() error { return errors.New("boom") })()
		if got, want := buf.String(), "numen: boom\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("error with label", func(t *testing.T) {
		var buf bytes.Buffer
		Report("numen", &buf, "plugins", func() error { return errors.New("boom") })()
		if got, want := buf.String(), "numen: plugins: boom\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("writer failure is ignored", func(t *testing.T) {
		Report("numen", failingWriter{}, "plugins", func() error { return errors.New("boom") })()
	})
}
