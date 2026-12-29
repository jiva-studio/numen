package reloads

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// AnswersInterval is the interval at which the logs of answers are listed. The host reports no change of them: they are
// not in the index.
const AnswersInterval = 5 * time.Second

type answerMoves struct {
	moves   Moves
	tickers ports.Tickers
	hasNew  func(context.Context) bool
}

// WithAnswers returns the moves, and a move for each time hasNew reports new answers.
func WithAnswers(moves Moves, tickers ports.Tickers, hasNew func(context.Context) bool) Moves {
	return answerMoves{moves: moves, tickers: tickers, hasNew: hasNew}
}

// WatchIndexChanges closes the channel when ctx ends or the moves stop.
func (m answerMoves) WatchIndexChanges(ctx context.Context) (<-chan host.Move, error) {
	moved, err := m.moves.WatchIndexChanges(ctx)
	if err != nil {
		return nil, err
	}
	m.hasNew(ctx)
	out := make(chan host.Move)
	go m.send(ctx, moved, out)
	return out, nil
}

func (m answerMoves) send(ctx context.Context, moved <-chan host.Move, out chan<- host.Move) {
	defer close(out)
	ticker := m.tickers.CreateTicker(AnswersInterval)
	defer ticker.Stop()
	for {
		move, isOpen := m.getNext(ctx, moved, ticker.GetChannel())
		if !isOpen {
			return
		}
		select {
		case out <- move:
		case <-ctx.Done():
			return
		}
	}
}

func (m answerMoves) getNext(ctx context.Context, moved <-chan host.Move, ticks <-chan time.Time) (host.Move, bool) {
	for {
		select {
		case <-ctx.Done():
			return host.Move{}, false
		case move, isOpen := <-moved:
			return move, isOpen
		case <-ticks:
			if m.hasNew(ctx) {
				return host.Move{}, true
			}
		}
	}
}
