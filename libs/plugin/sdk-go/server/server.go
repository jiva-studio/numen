package server

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"syscall"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/logs"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/internal/dispatch"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/internal/processio"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// tokenVar names the variable holding the token the host authenticates with.
const tokenVar = hostcall.PluginTokenEnv

func parseDefaultFlags() int {
	port := readFlagPort()
	if port == 0 {
		port = readEnvPort()
	}
	return port
}

func readFlagPort() int {
	if !flag.Parsed() {
		if flag.CommandLine.Lookup("port") == nil {
			flag.Int("port", 0, "Port to listen on")
		}
		flag.Parse()
	}
	f := flag.CommandLine.Lookup("port")
	if f == nil {
		return 0
	}
	port, err := strconv.Atoi(f.Value.String())
	if err != nil {
		return 0
	}
	return port
}

func readEnvPort() int {
	port, err := strconv.Atoi(os.Getenv(hostcall.PluginPortEnv))
	if err != nil {
		return 0
	}
	return port
}

// Option configures Server instances.
type Option func(*Server)

// readHeaderTimeout is how long a connection has to send the headers of a request.
const readHeaderTimeout = 5 * time.Second

// Server coordinates the lifecycle, authentication, and HTTP/2 transport of a plugin.
type Server struct {
	token           string
	linkedVars      map[string]string
	shutdownTimeout time.Duration
	onEvent         EventHandler
	lifecycle       *LifecycleServer
	mux             *http.ServeMux
	process         *processio.Process
	calls           *dispatch.Dispatcher
	closers         closers
}

// New constructs a plugin server using command flags, environment variables, and options.
func New(opts ...Option) *Server {
	port := parseDefaultFlags()
	return newServer(port, os.Getenv(tokenVar), opts, false)
}

// NewLinkedHandler returns the handler of a server that is not run as a process, for a host that links the
// plugin into its own binary and for servertest.NewHandler: a server with the services mount registers on it,
// which authenticates with the token vars holds under NUMEN_PLUGIN_TOKEN and reads no flag.
func NewLinkedHandler(vars map[string]string, mount func(*Server) error) (http.Handler, error) {
	return NewLinkedHandlerWithOptions(vars, mount)
}

// NewLinkedHandlerWithOptions is NewLinkedHandler with additional server options such as WithEventHandler.
func NewLinkedHandlerWithOptions(vars map[string]string, mount func(*Server) error, opts ...Option) (http.Handler, error) {
	token := vars[tokenVar]
	if token == "" {
		return nil, errors.New("empty auth token")
	}
	s := newServer(0, token, opts, true)
	s.linkedVars = vars
	if err := mount(s); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s.calls, nil
}

// Run starts a server, mounts services, and serves until shutdown.
// When mounting or serving fails, Run writes the error to standard error and exits with code 1.
func Run(mount func(*Server) error, opts ...Option) {
	if code := run(os.Stderr, mount, opts...); code != 0 {
		os.Exit(code)
	}
}

func run(errOut io.Writer, mount func(*Server) error, opts ...Option) int {
	s := New(opts...)
	err := mount(s)
	if err == nil {
		err = s.Serve()
	} else {
		err = errors.Join(err, s.Close())
	}
	if err == nil {
		return 0
	}
	if logClient, logErr := logs.NewClientFromEnv(); logErr == nil {
		if writeLogErr := logClient.Write(context.Background(), logs.Entry{
			Level:   logs.Error,
			Message: err.Error(),
		}); writeLogErr != nil {
			err = errors.Join(err, writeLogErr)
		}
	}
	if _, writeErr := fmt.Fprintf(errOut, "server error: %v\n", err); writeErr != nil {
		return 2
	}
	return 1
}

func newServer(port int, token string, opts []Option, linked bool) *Server {
	s := &Server{
		token: token,
		process: &processio.Process{
			Port:    port,
			Stdout:  os.Stdout,
			Stdin:   os.Stdin,
			Signals: []os.Signal{os.Interrupt, syscall.SIGTERM},
		},
		shutdownTimeout: 2 * time.Second,
		mux:             http.NewServeMux(),
	}
	s.calls = dispatch.New(s.mux, s.closers.close, clock.System{})
	for _, opt := range opts {
		opt(s)
	}

	var lifecycleOpts []LifecycleOption
	if linked {
		lifecycleOpts = append(lifecycleOpts, WithLifecycleShutdown(s.shutdownLinked))
	}
	s.lifecycle = NewLifecycleServer(make(chan struct{}), lifecycleOpts...)

	s.RegisterAuthenticated(numenv1connect.NewPluginLifecycleServiceHandler(lifecycleHandler{state: s.lifecycle}))
	if s.onEvent != nil {
		s.RegisterAuthenticated(numenv1connect.NewPluginEventServiceHandler(eventServer{handle: s.onEvent}))
	}

	return s
}

// GetHostEndpoint returns the address and credentials for callbacks to the host.
// A linked server receives them at registration. A plugin process reads its launch environment.
func (s *Server) GetHostEndpoint() (hostcall.Endpoint, error) {
	if s.linkedVars == nil {
		return hostcall.ReadEnv()
	}
	return hostcall.ReadVars(s.linkedVars)
}

// GetDataDir returns the data directory the host granted the plugin, as cache.GetDataDir does for a plugin process. A
// linked server reads it from the variables of its registration, so plugins linked into one binary keep apart.
func (s *Server) GetDataDir() (string, error) {
	if s.linkedVars == nil {
		return cache.GetDataDir()
	}
	dataDir := s.linkedVars[cache.EnvDataDir]
	if dataDir == "" {
		return "", fmt.Errorf("the host granted no directory: %s is not set", cache.EnvDataDir)
	}
	return dataDir, nil
}

// AddCloser adds what Close runs. A server that serves on a port runs it when Serve returns; a linked
// server runs it when the host shuts the plugin down.
func (s *Server) AddCloser(fn func() error) {
	s.closers.add(fn)
}

// Close stops accepting calls, cancels their contexts and waits for their handlers to return.
// It runs the closers once, last added first, and returns their joined errors on every call.
func (s *Server) Close() error {
	<-s.calls.BeginClose()
	return s.closers.err
}

func (s *Server) shutdownLinked() error {
	if !s.calls.CloseWithin(s.shutdownTimeout) {
		return context.DeadlineExceeded
	}
	return s.closers.err
}

// Register mounts a handler on the server multiplexer as it is: the handler checks the token itself, or
// serves a path that carries none.
func (s *Server) Register(pattern string, handler http.Handler) {
	s.mux.Handle(pattern, handler)
}

// RegisterAuthenticated mounts a handler that answers 401 to a request without the token of the host.
func (s *Server) RegisterAuthenticated(pattern string, handler http.Handler) {
	s.mux.Handle(pattern, RequireToken(s.token, handler))
}

// RoutePrefix is where the host forwards the plugin route: a window's GET of /plugin/<id>/<rest>
// that names no file of the plugin folder arrives at /plugin/<rest>.
const RoutePrefix = "/plugin/"

// RegisterRoute mounts handler for GET and HEAD requests at RoutePrefix+pattern, a pattern of
// http.ServeMux such as "pages/{page}". A request without the host's token is answered 401.
func (s *Server) RegisterRoute(pattern string, handler http.Handler) {
	s.RegisterAuthenticated(http.MethodGet+" "+RoutePrefix+pattern, handler)
}

// Lifecycle returns the lifecycle handler.
func (s *Server) Lifecycle() *LifecycleServer {
	return s.lifecycle
}

// SetConfigure registers the callback invoked during Configure RPC calls.
func (s *Server) SetConfigure(fn func(ctx context.Context, values map[string]string) error) {
	s.lifecycle.SetConfigure(fn)
}

// SetUpdateConfig registers a simplified configuration updater callback.
func (s *Server) SetUpdateConfig(fn func(values map[string]string)) {
	s.SetConfigure(func(_ context.Context, values map[string]string) error {
		fn(values)
		return nil
	})
}

// Listen binds the TCP listener and records the allocated port.
func (s *Server) Listen() (int, error) {
	return s.process.Listen(context.Background())
}

// Port returns the bound port, or the configured port when unbound.
func (s *Server) Port() int {
	return s.process.GetPort()
}

// OpenListener binds 127.0.0.1:0 for the listener the manifest declares under name; the ready line
// reports its port. Called from mount, before Serve. The server closes the listener when Serve
// returns, or on Close.
func (s *Server) OpenListener(name string) (net.Listener, error) {
	ln, err := s.process.OpenListener(name)
	if err != nil {
		return nil, err
	}
	s.closers.add(func() error {
		if err := ln.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			return fmt.Errorf("close listener %s: %w", name, err)
		}
		return nil
	})
	return ln, nil
}

// Serve runs the plugin process until shutdown and waits for its closers before returning.
func (s *Server) Serve() error {
	return s.serve(context.Background(), true)
}

// ServeContext runs until context cancellation or shutdown. On a shutdown timeout the last
// handler runs the closers when it returns.
func (s *Server) ServeContext(ctx context.Context) error {
	return s.serve(ctx, false)
}

func (s *Server) serve(ctx context.Context, waitForClose bool) (err error) {
	var timedOut bool
	defer func() {
		if timedOut && !waitForClose {
			select {
			case <-s.calls.BeginClose():
				err = errors.Join(err, s.closers.err)
			default:
			}
			return
		}
		err = errors.Join(err, s.Close())
	}()

	if s.token == "" {
		return errors.New("empty auth token")
	}
	if _, err := s.process.Listen(ctx); err != nil {
		return err
	}
	defer func() {
		if closeErr := s.process.CloseListener(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	httpSrv := s.newHTTPServer()

	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="the capacity of the made value does not change what the function returns"
	serveErrCh := make(chan error, 1)
	go serveHTTP(httpSrv, s.process.GetListener(), serveErrCh)

	if err := s.process.AnnounceReady(); err != nil {
		return err
	}

	stdinEOF := s.process.WatchStdin()
	sigCh, stopSignals := s.process.NotifySignals()
	defer stopSignals()

	served, err := waitForStop(ctx, s.lifecycle.ShutdownTrigger(), sigCh, stdinEOF, serveErrCh)
	if served {
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.shutdownTimeout)
	defer cancel()
	s.calls.Stop()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		timedOut = errors.Is(err, context.DeadlineExceeded)
		return fmt.Errorf("shutdown: %w", err)
	}

	return nil
}

func (s *Server) newHTTPServer() *http.Server {
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	return &http.Server{
		Handler:           s.calls,
		ReadHeaderTimeout: readHeaderTimeout,
		Protocols:         &protocols,
	}
}

func waitForStop(
	ctx context.Context, shutdown <-chan struct{}, sigCh <-chan os.Signal, stdinEOF <-chan struct{}, serveErrCh <-chan error,
) (served bool, err error) {
	select {
	case <-ctx.Done():
	case <-sigCh:
	case <-shutdown:
	case <-stdinEOF:
	case err := <-serveErrCh:
		if err != nil {
			return true, fmt.Errorf("serve: %w", err)
		}
		return true, nil
	}
	return false, nil
}

func serveHTTP(httpSrv *http.Server, listener net.Listener, errs chan<- error) {
	if err := httpSrv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		errs <- err
	}
	close(errs)
}
