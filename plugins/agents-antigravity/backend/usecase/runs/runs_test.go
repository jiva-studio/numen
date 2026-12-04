package runs

import (
	"errors"
	"testing"
)

func TestCloseCancelsARunningRunAndWaitsForIt(t *testing.T) {
	r := New()
	runCtx, end, err := r.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	isEnded := make(chan bool, 1)
	go func() {
		<-runCtx.Done()
		isEnded <- true
		end()
	}()
	if err := r.Close(); err != nil {
		t.Fatalf("Close = %v, want nil", err)
	}
	select {
	case <-isEnded:
	default:
		t.Fatal("Close returned before the run ended")
	}
	if _, _, err := r.Begin(t.Context()); !errors.Is(err, ErrClosed) {
		t.Errorf("Begin after Close = %v, want ErrClosed", err)
	}
	if err := r.Close(); err != nil {
		t.Errorf("second Close = %v, want nil", err)
	}
}

func TestEndedRunLeavesItsParentContext(t *testing.T) {
	r := New()
	runCtx, end, err := r.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	end()
	if runCtx.Err() == nil {
		t.Error("the context of an ended run is not canceled")
	}
	if t.Context().Err() != nil {
		t.Error("ending a run canceled its parent")
	}
}

func TestCloseReturnsTheKeptFailures(t *testing.T) {
	notEnded := errors.New("the endpoint is still open")
	r := New()
	r.KeepError(nil)
	r.KeepError(notEnded)
	if err := r.Close(); !errors.Is(err, notEnded) {
		t.Errorf("Close = %v, want the kept failure", err)
	}
}

func TestCloseWithNothingKeptReturnsNil(t *testing.T) {
	r := New()
	r.KeepError(nil)
	if err := r.Close(); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
}
