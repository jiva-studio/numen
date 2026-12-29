package reloads_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/reloads"
)

type manualTicker struct{ ticks chan time.Time }

func (m manualTicker) CreateTicker(time.Duration) ports.Ticker { return m }
func (m manualTicker) GetChannel() <-chan time.Time            { return m.ticks }
func (manualTicker) Reset(time.Duration)                       {}
func (manualTicker) Stop()                                     {}

func TestAMoveIsSentWhenThereAreNewAnswers(t *testing.T) {
	ticker := manualTicker{ticks: make(chan time.Time)}
	found := []bool{true, false, true}
	calls := 0
	hasNew := func(context.Context) bool {
		calls++
		return found[calls-1]
	}
	moved, err := reloads.WithAnswers(moves{channel: make(chan host.Move)}, ticker, hasNew).WatchIndexChanges(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ticker.ticks <- time.Time{}
	ticker.ticks <- time.Time{}
	if move, isOpen := <-moved; !isOpen || move.Err != nil {
		t.Fatalf("got %+v, open %v", move, isOpen)
	}
	if calls != 3 {
		t.Errorf("the answers were compared %d times, want 3", calls)
	}
}

func TestTheMovesOfTheIndexAreForwardedUntilTheyStop(t *testing.T) {
	channel := make(chan host.Move, 1)
	channel <- host.Move{Err: errors.New("move boom")}
	close(channel)
	moved, err := reloads.WithAnswers(moves{channel: channel}, manualTicker{ticks: nil}, func(context.Context) bool { return false }).
		WatchIndexChanges(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if move := <-moved; move.Err == nil {
		t.Error("the failure of the moves was not forwarded")
	}
	if _, isOpen := <-moved; isOpen {
		t.Error("the moves are open after the index stopped")
	}
	if _, err := reloads.WithAnswers(moves{err: errors.New("watch boom")}, nil, nil).WatchIndexChanges(t.Context()); err == nil {
		t.Error("the moves that cannot be followed returned no error")
	}
}
