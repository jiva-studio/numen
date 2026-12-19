// Package loops keeps the background work of a plugin running: the session over the server of a setting, the wake of
// a vault and the entropy of the machine.
package loops

import (
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

const streamConnectTimeout = 10 * time.Second

// Random reads the entropy of the machine.
func NewRandom() io.Reader { return rand.Reader }

// Addresses are the two servers of a session: the sync server and the server this device signs in to.
type Addresses struct {
	Sync   string
	SignIn string
}

// IsSet reports whether both addresses are set; a session needs both.
func (a Addresses) IsSet() bool { return a.Sync != "" && a.SignIn != "" }

// Start builds the session over the addresses: the value its callers use, and the loops that run until ctx ends.
type Start[T any] func(ctx context.Context, addresses Addresses) (T, map[string]func(context.Context) error)

// Supervisor runs the loops of one session at a time and runs them again when an address changes.
type Supervisor[T any] struct {
	start Start[T]

	configure sync.Mutex
	mu        sync.Mutex
	addresses Addresses
	options   string
	cancel    context.CancelFunc
	done      chan struct{}
	current   T
	isStarted bool
}

// NewSupervisor returns a supervisor that runs nothing until it is given both addresses.
func NewSupervisor[T any](start Start[T]) *Supervisor[T] {
	var none T
	return &Supervisor[T]{
		start: start, configure: sync.Mutex{}, mu: sync.Mutex{}, addresses: Addresses{Sync: "", SignIn: ""}, options: "", cancel: nil, done: nil, current: none, isStarted: false,
	}
}

// Get returns the value of the running session, and false when none runs.
func (s *Supervisor[T]) Get() (T, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current, s.isStarted
}

// Configure runs the session over the addresses; a missing address runs none, and the addresses that run with the same options are left alone. The options are the settings the session is built from besides the addresses. It
// waits for the old loops and builds the new session without holding the lock Get takes, so Get never waits on it.
func (s *Supervisor[T]) Configure(addresses Addresses, options string) {
	s.configure.Lock()
	defer s.configure.Unlock()
	s.mu.Lock()
	isSame := addresses == s.addresses && options == s.options && s.cancel != nil
	s.mu.Unlock()
	if isSame {
		return
	}
	s.stopLoops()
	if !addresses.IsSet() {
		return
	}
	s.startLoops(addresses, options)
}

// Stop ends the loops and waits for them.
func (s *Supervisor[T]) Stop() {
	s.configure.Lock()
	defer s.configure.Unlock()
	s.stopLoops()
}

func (s *Supervisor[T]) startLoops(addresses Addresses, options string) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	current, loops := s.start(ctx, addresses)
	s.mu.Lock()
	s.addresses, s.options, s.cancel, s.done, s.current, s.isStarted = addresses, options, cancel, done, current, true
	s.mu.Unlock()
	var group sync.WaitGroup
	for name, run := range loops {
		group.Go(func() { report(ctx, name, run(ctx)) })
	}
	go func() {
		group.Wait()
		cancel()
		close(done)
	}()
}

func (s *Supervisor[T]) stopLoops() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	var none T
	s.addresses, s.options, s.cancel, s.done, s.current, s.isStarted = Addresses{Sync: "", SignIn: ""}, "", nil, nil, none, false
	s.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
}

func report(ctx context.Context, name string, err error) {
	if ctx.Err() == nil {
		slog.Warn("a loop of Numen Sync ended", "loop", name, "error", err)
	}
}

// NewStreamHTTP returns the client of a long response: it has no Timeout, which would end the read of the body,
// and ends an open whose headers do not come within headerTimeout. A connection left idle closes after headerTimeout too,
// so the clients of the streams a reload replaced hold none.
func NewStreamHTTP(headerTimeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: streamConnectTimeout}
	return &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   streamConnectTimeout,
		ResponseHeaderTimeout: headerTimeout,
		IdleConnTimeout:       headerTimeout,
	}}
}
