// Package connections tells the connections of an HTTP server that serve a call from the ones that only stay open.
package connections

import (
	"context"
	"net"
	"net/http"
	"sync"
)

// Tracker holds the open connections of a server and whether each one serves a call. A connection serves a
// call from the start of its handler until the answer is sent.
type Tracker struct {
	mu        sync.Mutex
	serving   map[net.Conn]bool
	isClosing bool
}

type connectionKey struct{}

// NewTracker returns a tracker of no connection.
func NewTracker() *Tracker {
	return &Tracker{serving: map[net.Conn]bool{}}
}

// Track takes the new state of a connection. It is the ConnState of the server.
func (t *Tracker) Track(conn net.Conn, state http.ConnState) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch state {
	case http.StateNew:
		t.serving[conn] = false
		if t.isClosing {
			closeConnection(conn)
		}
	case http.StateIdle:
		t.serving[conn] = false
	case http.StateClosed, http.StateHijacked:
		delete(t.serving, conn)
	case http.StateActive:
		// The connection has sent the first byte of a request. The call starts once the handler runs.
	}
}

// AddToContext returns the context with the connection, which StartCall reads. It is the ConnContext of the server.
func (t *Tracker) AddToContext(ctx context.Context, conn net.Conn) context.Context {
	return context.WithValue(ctx, connectionKey{}, conn)
}

// StartCall marks the connection of the context of a request as serving a call.
func (t *Tracker) StartCall(ctx context.Context) {
	conn, isConnection := ctx.Value(connectionKey{}).(net.Conn)
	if !isConnection {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.serving[conn] = true
}

// CloseWithoutCall closes every connection that serves no call, and each connection opened after it.
func (t *Tracker) CloseWithoutCall() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.isClosing = true
	for conn, isServing := range t.serving {
		if !isServing {
			closeConnection(conn)
		}
	}
}

func closeConnection(conn net.Conn) {
	// The server closes the connection again when its read fails and reports nothing about it.
	if err := conn.Close(); err != nil {
		return
	}
}
