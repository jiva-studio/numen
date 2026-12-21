package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Served is a vault opened as the window opens it: its index, its watcher and its plugins. NewHandler answers the
// requests of the window over it, the services of the plugins among them, and Close closes it.
type Served struct {
	NewHandler func(files http.Handler, named ...string) http.Handler
	Close      func() error
}

const readHeaderTimeout = 10 * time.Second

var errServing = errors.New("another numen serve answers on the socket")

type serveCommand struct {
	session Session
}

func (serveCommand) Name() string { return "serve" }

func (serveCommand) Synopsis() string {
	return "  numen serve <vault>                      keep the vault open with its plugins, without a window, until stopped"
}

func (c serveCommand) Run(ctx context.Context, term terminal, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: numen serve <vault>")
	}
	vaults, err := c.session.OpenVaults()
	if err != nil {
		return err
	}
	v, err := vaults.Show.Execute(args[0])
	if err != nil {
		return err
	}
	socket := c.session.GetSocket()
	listener, err := listenSocket(ctx, socket)
	if err != nil {
		return err
	}
	served, err := c.session.Serve(ctx, v, term.errOut)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	r := newReporter(term.out)
	r.WriteFormat("serving %s\n  path   %s\n  socket %s\n", v.Name, v.Path, socket)
	if err := r.Err(); err != nil {
		return errors.Join(err, listener.Close(), served.Close())
	}
	return serveUntilDone(ctx, listener, served)
}

// listenSocket listens on a socket only this user can reach. A socket file that no process answers on is left by
// a serve that did not end, and is replaced.
func listenSocket(ctx context.Context, path string) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("make the folder of the socket: %w", err)
	}
	var dialer net.Dialer
	if conn, err := dialer.DialContext(ctx, "unix", path); err == nil {
		return nil, errors.Join(fmt.Errorf("%w: %s", errServing, path), conn.Close())
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove the socket of an ended serve: %w", err)
	}
	var config net.ListenConfig
	listener, err := config.Listen(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen on the socket: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, errors.Join(fmt.Errorf("limit the socket to this user: %w", err), listener.Close())
	}
	return listener, nil
}

// serveUntilDone answers on the socket until ctx ends or the server fails, then closes the server and the vault.
func serveUntilDone(ctx context.Context, listener net.Listener, served Served) error {
	server := &http.Server{Handler: served.NewHandler(http.NotFoundHandler()), ReadHeaderTimeout: readHeaderTimeout}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	var err error
	select {
	case <-ctx.Done():
	case err = <-failed:
	}
	// A stream such as a status watch never ends on its own, so the server closes instead of waiting for it.
	closeErr := server.Close()
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return errors.Join(err, closeErr, served.Close())
}
