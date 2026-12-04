package plugin

import (
	"context"
	"sync"
)

// sharedStarts counts the callers that wait for each start of a plugin process, by the channel the supervisor
// closes when that start ends. A start runs on a context of its own: it is canceled when the last caller stops waiting
// before any caller took the plugin. A starter canceled before its start succeeded has its lease returned once no
// caller waits for the start.
type sharedStarts struct {
	mu     sync.Mutex
	starts map[<-chan struct{}]*sharedStart
}

type sharedStart struct {
	waiters        int
	cancel         context.CancelFunc
	isTaken        bool
	isCanceled     bool
	isFinished     bool
	isStarterGone  bool
	releaseStarter func()
}

func newSharedStarts() *sharedStarts {
	return &sharedStarts{starts: make(map[<-chan struct{}]*sharedStart)}
}

func (s *sharedStarts) getOrCreateStart(key <-chan struct{}) *sharedStart {
	start, ok := s.starts[key]
	if !ok {
		start = &sharedStart{}
		s.starts[key] = start
	}
	return start
}

func (s *sharedStarts) begin(key <-chan struct{}, cancel context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := s.getOrCreateStart(key)
	start.cancel = cancel
	start.waiters++
}

func (s *sharedStarts) join(key <-chan struct{}) *sharedStart {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := s.getOrCreateStart(key)
	start.waiters++
	return start
}

func (s *sharedStarts) isCanceled(start *sharedStart) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return start.isCanceled
}

func (s *sharedStarts) leave(key <-chan struct{}, isTaken bool) {
	s.mu.Lock()
	start := s.starts[key]
	start.isTaken = start.isTaken || isTaken
	run := s.leaveLocked(key, start)
	s.mu.Unlock()
	if run != nil {
		run()
	}
}

func (s *sharedStarts) abandon(key <-chan struct{}) bool {
	s.mu.Lock()
	start := s.starts[key]
	start.isStarterGone = true
	run := s.leaveLocked(key, start)
	isCanceled := start.isCanceled
	s.mu.Unlock()
	if run != nil {
		run()
	}
	return isCanceled
}

func (s *sharedStarts) leaveLocked(key <-chan struct{}, start *sharedStart) func() {
	start.waiters--
	if start.waiters > 0 {
		return nil
	}
	if start.isFinished {
		delete(s.starts, key)
		return start.getRelease()
	}
	if start.cancel == nil {
		delete(s.starts, key)
		return nil
	}
	if start.isTaken {
		return nil
	}
	start.isCanceled = true
	return start.cancel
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
