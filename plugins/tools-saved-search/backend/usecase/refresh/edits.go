package refresh

import (
	"context"
	"sync"
)

// edits are the checks and runs started by the latest edit of each note. A new edit of a note cancels the
// one before it, and the end of the last watch of a note cancels its run. A run started while a check of
// the note is on its way belongs to an older edit, so it leaves that check alone and is not kept.
type edits struct {
	mu      sync.Mutex
	next    int
	current map[watchKey]edit
}

type edit struct {
	id     int
	cancel context.CancelFunc
	isRun  bool
}

func newEdits() *edits {
	// gomutants:disable-next-line INTEGER_INCREMENT reason="run ids are compared only for equality and the first id stays nonzero"
	return &edits{mu: sync.Mutex{}, next: 0, current: map[watchKey]edit{}}
}

func (e *edits) start(ctx context.Context, key watchKey, isRun bool) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	e.mu.Lock()
	defer e.mu.Unlock()
	previous, isFound := e.current[key]
	if isFound && isRun && !previous.isRun {
		return ctx, cancel
	}
	if isFound {
		previous.cancel()
	}
	// gomutants:disable-next-line INCREMENT_DECREMENT reason="either direction gives distinct nonzero ids until the counter wraps"
	e.next++
	id := e.next
	e.current[key] = edit{id: id, cancel: cancel, isRun: isRun}
	return ctx, func() {
		e.mu.Lock()
		if e.current[key].id == id {
			delete(e.current, key)
		}
		e.mu.Unlock()
		cancel()
	}
}

func (e *edits) getRunID(key watchKey) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="an absent edit has isRun false"
	if one, isFound := e.current[key]; isFound && one.isRun {
		return one.id
	}
	return 0
}

func (e *edits) cancelRun(key watchKey, id int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="an absent edit has isRun false"
	if one, isFound := e.current[key]; isFound && one.isRun && one.id == id {
		one.cancel()
		delete(e.current, key)
	}
}
