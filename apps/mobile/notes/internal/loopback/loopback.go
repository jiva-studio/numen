// Package loopback opens the ports the core serves the page on. Every one is a port of 127.0.0.1.
package loopback

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"
)

// Listener is a listener on a loopback port, and the port.
type Listener struct {
	net.Listener
	Port int
}

// Listen opens a loopback port, which the system chooses.
func Listen(ctx context.Context) (Listener, error) {
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return Listener{}, err
	}
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return Listener{}, errors.Join(fmt.Errorf("listening on %s, which is no TCP address", listener.Addr()), listener.Close())
	}
	return Listener{Listener: listener, Port: addr.Port}, nil
}

// acceptTimeout is how long IsAccepting waits for a port to take a connection.
const acceptTimeout = time.Second

// IsAccepting reports whether a loopback port takes a connection.
func IsAccepting(port int) bool {
	ctx, cancel := context.WithTimeout(context.Background(), acceptTimeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	return conn.Close() == nil
}
