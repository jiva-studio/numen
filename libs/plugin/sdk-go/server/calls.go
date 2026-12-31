package server

import (
	"context"
	"net/http"
	"sync"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type call struct {
	cancel context.CancelFunc
}

// calls tracks handlers until they return, including those that ignore cancellation.
type calls struct {
	mu      sync.Mutex
	active  map[*call]struct{}
	stopped bool
	closing bool
	closed  chan struct{}
}

func (s *Server) serveCall(w http.ResponseWriter, r *http.Request) {
	// Shutdown can wait for every other call, including Configure on the same service.
	if r.URL.Path == numenv1connect.PluginLifecycleServiceShutdownProcedure {
		s.mux.ServeHTTP(w, r)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	current := &call{cancel: cancel}
	s.calls.mu.Lock()
	if s.calls.stopped {
		s.calls.mu.Unlock()
		http.Error(w, "plugin is stopping", http.StatusServiceUnavailable)
		return
	}
	s.calls.active[current] = struct{}{}
	s.calls.mu.Unlock()
	defer s.endCall(current)
	s.mux.ServeHTTP(w, r.WithContext(ctx))
}

func (s *Server) endCall(current *call) {
	s.calls.mu.Lock()
	delete(s.calls.active, current)
	isLast := s.calls.closing && len(s.calls.active) == 0
	s.calls.mu.Unlock()
	if isLast {
		s.finishClose()
	}
}

func (s *Server) stopCalls() {
	s.calls.mu.Lock()
	defer s.calls.mu.Unlock()
	if s.calls.stopped {
		return
	}
	s.calls.stopped = true
	for current := range s.calls.active {
		current.cancel()
	}
}

// beginClose gives the last handler responsibility for cleanup if the shutdown deadline expires.
func (s *Server) beginClose() {
	s.stopCalls()
	s.calls.mu.Lock()
	if s.calls.closing {
		s.calls.mu.Unlock()
		return
	}
	s.calls.closing = true
	isIdle := len(s.calls.active) == 0
	s.calls.mu.Unlock()
	if isIdle {
		s.finishClose()
	}
}

func (s *Server) finishClose() {
	s.closers.close()
	close(s.calls.closed)
}
