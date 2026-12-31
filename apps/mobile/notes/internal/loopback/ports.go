package loopback

import (
	"context"
	"errors"
	"net"
	"slices"
	"sync"
)

// ErrIndex is the error of a port asked for before the ports in front of it.
var ErrIndex = errors.New("a port is opened after the ports before it")

// ErrClosed is the error of a port asked for after Close.
var ErrClosed = errors.New("the ports are closed")

// Ports holds the port that serves the page and the ports added for its streams, in the order they were opened. The page
// names an added port by its index: the next index opens a port, and a page that loads again asks from 0 and gets the ports
// that are open.
type Ports struct {
	page     int
	mu       sync.Mutex
	numbers  []int
	isClosed bool
}

// NewPorts returns the ports with none added to page.
func NewPorts(page int) *Ports { return &Ports{page: page} }

// Page returns the port that serves the page.
func (p *Ports) Page() int { return p.page }

// Open returns the added port at index, and opens it when it is the next one. The caller serves and closes opened, which is
// nil when the port was open.
func (p *Ports) Open(ctx context.Context, index int) (port int, opened net.Listener, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.isClosed {
		return 0, nil, ErrClosed
	}
	if index < 0 || index > len(p.numbers) {
		return 0, nil, ErrIndex
	}
	if index < len(p.numbers) {
		return p.numbers[index], nil, nil
	}
	listener, err := Listen(ctx)
	if err != nil {
		return 0, nil, err
	}
	p.numbers = append(p.numbers, listener.Port)
	return listener.Port, listener, nil
}

// Close keeps new ports from opening. The open ones stay with whoever serves them.
func (p *Ports) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.isClosed = true
}

// IsAccepting reports whether the port of the page and every added port takes a connection.
func (p *Ports) IsAccepting() bool {
	p.mu.Lock()
	numbers := append([]int{p.page}, p.numbers...)
	p.mu.Unlock()
	return !slices.ContainsFunc(numbers, func(port int) bool { return !IsAccepting(port) })
}
