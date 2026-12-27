package hostendpoint

import (
	"context"
	"net"
	"net/http"
	"sync"
)

// openConnections holds the open connections of a server and whether each one serves a call. A connection serves a
// call from the start of its handler until the answer is sent.
type openConnections struct {
	mu        sync.Mutex
	serving   map[net.Conn]bool
	isClosing bool
}

type connectionKey struct{}

func newOpenConnections() *openConnections {
	return &openConnections{serving: map[net.Conn]bool{}}
}

func (o *openConnections) track(conn net.Conn, state http.ConnState) {
	o.mu.Lock()
	defer o.mu.Unlock()
	switch state {
	case http.StateNew:
		o.serving[conn] = false
		if o.isClosing {
			closeConnection(conn)
		}
	case http.StateIdle:
		o.serving[conn] = false
	case http.StateClosed, http.StateHijacked:
		delete(o.serving, conn)
	case http.StateActive:
		// The connection has sent the first byte of a request. The call starts once the handler runs.
	}
}

func (o *openConnections) addToContext(ctx context.Context, conn net.Conn) context.Context {
	return context.WithValue(ctx, connectionKey{}, conn)
}

func (o *openConnections) startCall(ctx context.Context) {
	conn, isConnection := ctx.Value(connectionKey{}).(net.Conn)
	if !isConnection {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.serving[conn] = true
}

func (o *openConnections) closeWithoutCall() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.isClosing = true
	for conn, isServing := range o.serving {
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
