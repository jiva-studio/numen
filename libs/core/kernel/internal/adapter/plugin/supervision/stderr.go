package supervision

import (
	"slices"
	"sync"
	"time"
)

const (
	stderrTailLines = 10
	// stderrDrainWait bounds the wait for the end of stderr of a plugin that failed to start; a child of the
	// plugin that inherited stderr can hold it open after the plugin exited.
	stderrDrainWait = time.Second
)

// stderrTail keeps the last lines one launch of a plugin process wrote to stderr.
type stderrTail struct {
	mu    sync.Mutex
	lines []string
	limit int
	done  chan struct{}
}

func newStderrTail(limit int) *stderrTail {
	return &stderrTail{limit: limit, done: make(chan struct{})}
}

func (t *stderrTail) add(line string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lines = append(t.lines, line)
	if len(t.lines) > t.limit {
		t.lines = slices.Delete(t.lines, 0, len(t.lines)-t.limit)
	}
}

func (t *stderrTail) finish() {
	if t != nil {
		close(t.done)
	}
}

// getLines returns the lines once stderr ended, or the lines read so far once wait passed.
func (t *stderrTail) getLines(wait time.Duration) []string {
	if t == nil {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-t.done:
	case <-timer.C:
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.lines)
}

// stderrLinesError carries the lines a plugin wrote to stderr before its start failed. Its text is the
// text of the error it wraps: the lines are in the log already.
type stderrLinesError struct {
	err   error
	lines []string
}

func (e *stderrLinesError) Error() string { return e.err.Error() }

func (e *stderrLinesError) Unwrap() error { return e.err }

func addStderrLines(err error, lines []string) error {
	if len(lines) == 0 {
		return err
	}
	return &stderrLinesError{err: err, lines: lines}
}
