package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"
)

// localListener is a listener on a loopback port, and the port.
type localListener struct {
	net.Listener
	port int
}

func listenLocal(ctx context.Context) (localListener, error) {
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return localListener{}, err
	}
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return localListener{}, errors.Join(fmt.Errorf("listening on %s, which is no TCP address", listener.Addr()), listener.Close())
	}
	return localListener{Listener: listener, port: addr.Port}, nil
}

// acceptTimeout is how long Start waits for its own port to take a connection.
const acceptTimeout = time.Second

func isAccepting(port int) bool {
	ctx, cancel := context.WithTimeout(context.Background(), acceptTimeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	return conn.Close() == nil
}
