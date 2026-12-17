package shutdown

import (
	"bytes"
	"errors"
	"slices"
	"strings"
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
	t.Run("nil error reports nothing", func(t *testing.T) {
		var reported []error
		Report(func() error { return nil }, func(err error) { reported = append(reported, err) })()
		if len(reported) != 0 {
			t.Errorf("reported = %v, want nothing", reported)
		}
	})

	t.Run("error is reported", func(t *testing.T) {
		var reported []error
		Report(func() error { return errors.New("boom") }, func(err error) { reported = append(reported, err) })()
		if len(reported) != 1 || reported[0].Error() != "boom" {
			t.Errorf("reported = %v, want boom", reported)
		}
	})
}

func TestPrint(t *testing.T) {
	t.Run("error without label", func(t *testing.T) {
		var buf bytes.Buffer
		Print(&buf, "numen", "")(errors.New("boom"))
		if got, want := buf.String(), "numen: boom\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("error with label", func(t *testing.T) {
		var buf bytes.Buffer
		Print(&buf, "numen", "plugins")(errors.New("boom"))
		if got, want := buf.String(), "numen: plugins: boom\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("writer failure is ignored", func(t *testing.T) {
		Print(failingWriter{}, "numen", "plugins")(errors.New("boom"))
	})
}

// A step that panics, as the stop of a plugin can, leaves the steps after it to run: the index is
// still flushed.
func TestTheStepsAfterAPanickingStepStillRun(t *testing.T) {
	var ran []string
	mark := func(what string) func() { return func() { ran = append(ran, what) } }
	var stopPlugin func()
	steps := NewSequence(mark("page"), func() { stopPlugin() }, mark("index"))

	func() {
		defer func() {
			if fault := recover(); fault != nil {
				t.Errorf("the panic of a step left the sequence: %v", fault)
			}
		}()
		steps.Run()
	}()

	if want := []string{"page", "index"}; !slices.Equal(ran, want) {
		t.Errorf("the steps that ran were %v, want %v", ran, want)
	}
}

// A step that panics is reported with its fault, and a step that returns is not reported at all.
func TestAPanickingStepIsReportedAndAReturningOneIsNot(t *testing.T) {
	var out bytes.Buffer
	runStep(func() {}, &out)
	if out.Len() != 0 {
		t.Errorf("a step that returned was reported: %q", out.String())
	}

	var stopPlugin func()
	runStep(func() { stopPlugin() }, &out)
	if got := out.String(); !strings.HasPrefix(got, "shutdown: a step panicked: runtime error: ") {
		t.Errorf("a step that panicked was reported as %q", got)
	}
}
