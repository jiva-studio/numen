package plugin

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
)

// sharedStarts counts the callers that wait for each start of a plugin process, by the channel the supervisor
// closes when that start ends. A start runs on a context of its own: it is canceled when the last caller leaves
// before the process is attached. A starter that left a start that succeeded has its lease returned once no
// caller waits any more.
type sharedStarts struct {
	mu     sync.Mutex
	starts map[<-chan struct{}]*sharedStart
}

type sharedStart struct {
	sup            *lifecycle.Supervisor
	waiters        int
	cancel         context.CancelFunc
	isFinished     bool
	isStarterGone  bool
	releaseStarter func()
}

func newSharedStarts() *sharedStarts {
	return &sharedStarts{starts: make(map[<-chan struct{}]*sharedStart)}
}

func (s *sharedStarts) getLocked(key <-chan struct{}) *sharedStart {
	start, ok := s.starts[key]
	if !ok {
		start = &sharedStart{}
		s.starts[key] = start
	}
	return start
}

func (s *sharedStarts) begin(key <-chan struct{}, sup *lifecycle.Supervisor, cancel context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := s.getLocked(key)
	start.sup = sup
	start.cancel = cancel
	start.waiters++
}

func (s *sharedStarts) join(key <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getLocked(key).waiters++
}

func (s *sharedStarts) leave(key <-chan struct{}) {
	s.mu.Lock()
	run := s.leaveLocked(key)
	s.mu.Unlock()
	if run != nil {
		run()
	}
}

func (s *sharedStarts) abandon(key <-chan struct{}) {
	s.mu.Lock()
	s.starts[key].isStarterGone = true
	run := s.leaveLocked(key)
	s.mu.Unlock()
	if run != nil {
		run()
	}
}

func (s *sharedStarts) leaveLocked(key <-chan struct{}) func() {
	start := s.starts[key]
	start.waiters--
	if start.waiters > 0 {
		return nil
	}
	if !start.isFinished {
		if start.cancel == nil {
			delete(s.starts, key)
			return nil
		}
		if start.sup.GetState() == lifecycle.StateActivating {
			return start.cancel
		}
		return nil
	}
	delete(s.starts, key)
	return start.getRelease()
}

func (s *sharedStarts) finish(key <-chan struct{}, releaseStarter func()) {
	s.mu.Lock()
	start := s.starts[key]
	start.isFinished = true
	start.releaseStarter = releaseStarter
	var run func()
	if start.waiters == 0 {
		delete(s.starts, key)
		run = start.getRelease()
	}
	s.mu.Unlock()
	if run != nil {
		run()
	}
}

func (start *sharedStart) getRelease() func() {
	if start.isStarterGone {
		return start.releaseStarter
	}
	return nil
}
