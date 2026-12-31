package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type bearerAuthInterceptor struct {
	token string
}

func (b *bearerAuthInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if b.token != "" {
			req.Header().Set("Authorization", "Bearer "+b.token)
		}
		return next(ctx, req)
	}
}

func (b *bearerAuthInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (b *bearerAuthInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *safeBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *safeBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func TestServerLifecycleRPC(t *testing.T) {
	var stdout safeBuffer
	testToken := "secret-token-123"

	var configuredValues map[string]string
	var configureMu sync.Mutex

	s := New(
		withPort(0),
		withToken(testToken),
		withStdout(&stdout),
		withStdin(nil),
	)
	s.SetConfigure(func(_ context.Context, vals map[string]string) error {
		configureMu.Lock()
		configuredValues = vals
		configureMu.Unlock()
		return nil
	})

	port, err := s.Listen()
	if err != nil {
		t.Fatalf("Listen failed: %v", err)
	}
	if port <= 0 {
		t.Fatalf("expected positive port, got %d", port)
	}

	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- s.Serve()
	}()

	client := numenv1connect.NewPluginLifecycleServiceClient(
		http.DefaultClient,
		fmt.Sprintf("http://127.0.0.1:%d", port),
		connect.WithInterceptors(&bearerAuthInterceptor{token: testToken}),
	)

	ctx := t.Context()

	// 1. Ping
	pingResp, err := client.Ping(ctx, connect.NewRequest(&v1.PingRequest{}))
	if err != nil {
		t.Fatalf("Ping failed: %v", err)
	}
	if got := pingResp.Msg.GetProtocol(); got != ProtocolVersion || ProtocolVersion != 1 {
		t.Errorf("protocol = %d, want %d (1)", got, ProtocolVersion)
	}

	// 2. Configure
	_, err = client.Configure(ctx, connect.NewRequest(&v1.ConfigureRequest{
		Values: map[string]string{"theme": "dark", "zoom": "120"},
	}))
	if err != nil {
		t.Fatalf("Configure failed: %v", err)
	}

	configureMu.Lock()
	if configuredValues["theme"] != "dark" || configuredValues["zoom"] != "120" {
		t.Errorf("configuredValues = %v, want theme=dark zoom=120", configuredValues)
	}
	configureMu.Unlock()

	// Verify GetConfig and AllConfigs
	val, ok := s.Lifecycle().GetConfig("theme")
	if !ok || val != "dark" {
		t.Errorf("GetConfig(theme) = (%q, %v), want (dark, true)", val, ok)
	}
	all := s.Lifecycle().AllConfigs()
	if len(all) != 2 || all["zoom"] != "120" {
		t.Errorf("AllConfigs = %v, want 2 items", all)
	}

	// 3. Verify handshake output
	handshake := stdout.String()
	expectedHandshake := fmt.Sprintf("NUMEN_READY port=%d\n", port)
	if !strings.Contains(handshake, expectedHandshake) {
		t.Errorf("handshake output = %q, want containing %q", handshake, expectedHandshake)
	}

	// 4. Shutdown
	_, err = client.Shutdown(ctx, connect.NewRequest(&v1.ShutdownRequest{}))
	if err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}

	select {
	case err := <-serveErrCh:
		if err != nil {
			t.Fatalf("Serve returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not exit within timeout")
	}
}

func TestAuthInterceptor(t *testing.T) {
	testToken := "valid-auth-token"
	s := New(
		withPort(0),
		withToken(testToken),
		withStdout(io.Discard),
		withStdin(nil),
	)

	port, err := s.Listen()
	if err != nil {
		t.Fatalf("Listen failed: %v", err)
	}

	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- s.Serve()
	}()
	defer func() {
		s.Lifecycle().TriggerShutdown()
		waitServe(t, serveErrCh)
	}()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	ctx := t.Context()

	// Case 1: missing token -> unauthenticated
	unauthClient := numenv1connect.NewPluginLifecycleServiceClient(http.DefaultClient, baseURL)
	_, err = unauthClient.Ping(ctx, connect.NewRequest(&v1.PingRequest{}))
	if err == nil || connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("expected CodeUnauthenticated, got %v", err)
	}

	// Case 2: wrong token -> unauthenticated
	wrongClient := numenv1connect.NewPluginLifecycleServiceClient(
		http.DefaultClient,
		baseURL,
		connect.WithInterceptors(&bearerAuthInterceptor{token: "wrong-token"}),
	)
	_, err = wrongClient.Ping(ctx, connect.NewRequest(&v1.PingRequest{}))
	if err == nil || connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("expected CodeUnauthenticated, got %v", err)
	}

	// Case 3: valid token -> ok
	validClient := numenv1connect.NewPluginLifecycleServiceClient(
		http.DefaultClient,
		baseURL,
		connect.WithInterceptors(&bearerAuthInterceptor{token: testToken}),
	)
	_, err = validClient.Ping(ctx, connect.NewRequest(&v1.PingRequest{}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestServerStdinEOFShutdown(t *testing.T) {
	stdinReader, stdinWriter := io.Pipe()

	s := New(
		withPort(0),
		withToken("stdin-token"),
		withStdout(io.Discard),
		withStdin(stdinReader),
	)

	if _, err := s.Listen(); err != nil {
		t.Fatalf("Listen failed: %v", err)
	}

	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- s.Serve()
	}()

	// Closing writer sends EOF to stdin reader
	if err := stdinWriter.Close(); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-serveErrCh:
		if err != nil {
			t.Fatalf("Serve returned error on stdin EOF: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not exit on stdin EOF")
	}
}

func TestServerContextCancellation(t *testing.T) {
	s := New(
		withPort(0),
		withToken("cancel-token"),
		withStdout(io.Discard),
		withStdin(nil),
	)

	if _, err := s.Listen(); err != nil {
		t.Fatalf("Listen failed: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- s.ServeContext(ctx)
	}()

	cancel()

	select {
	case err := <-serveErrCh:
		if err != nil {
			t.Fatalf("ServeContext returned error on cancel: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ServeContext did not exit on cancellation")
	}
}

func TestServerShutdownTimeoutError(t *testing.T) {
	reqStarted := make(chan struct{})
	cancelled := make(chan struct{})
	closed := make(chan struct{})
	blockReq := make(chan struct{})
	var closeOnce sync.Once
	defer closeOnce.Do(func() {
		close(blockReq)
	})

	s := New(
		withPort(0),
		withToken("timeout-token"),
		withStdout(io.Discard),
		withStdin(nil),
		withShutdownTimeout(10*time.Millisecond),
	)

	s.AddCloser(func() error { close(closed); return nil })
	s.Register("/block", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(reqStarted)
		select {
		case <-r.Context().Done():
			close(cancelled)
		case <-blockReq:
			return
		}
		<-blockReq
		w.WriteHeader(http.StatusOK)
	}))

	port, err := s.Listen()
	if err != nil {
		t.Fatalf("Listen failed: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- s.ServeContext(ctx)
	}()

	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/block", port), nil)
		if err != nil {
			t.Error(err)
			return
		}
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			if closeErr := resp.Body.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		}
	}()

	select {
	case <-reqStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight request did not reach handler")
	}

	cancel()

	select {
	case err := <-serveErrCh:
		if err == nil {
			t.Fatal("expected shutdown error, got nil")
		}
		if !strings.Contains(err.Error(), "shutdown:") || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected error wrapping shutdown: and DeadlineExceeded, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ServeContext did not return within timeout")
	}

	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not cancel the handler")
	}
	select {
	case <-closed:
		t.Fatal("the closer ran while the handler was blocked")
	default:
	}
	closeOnce.Do(func() {
		close(blockReq)
	})
	select {
	case <-reqDone:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight request did not complete")
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("the closer did not run after the handler returned")
	}
}

// protoRecorder records the HTTP version of every response it carries.
type protoRecorder struct {
	next   http.RoundTripper
	mu     sync.Mutex
	majors []int
}

func (p *protoRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := p.next.RoundTrip(req)
	if resp != nil {
		p.mu.Lock()
		p.majors = append(p.majors, resp.ProtoMajor)
		p.mu.Unlock()
	}
	return resp, err
}

func TestServerAnswersHTTP1AndUnencryptedHTTP2(t *testing.T) {
	const testToken = "proto-token"
	s := New(withPort(0), withToken(testToken), withStdout(io.Discard), withStdin(nil))
	port, err := s.Listen()
	if err != nil {
		t.Fatalf("Listen failed: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	serveErrCh := make(chan error, 1)
	go func() { serveErrCh <- s.ServeContext(ctx) }()
	t.Cleanup(func() {
		cancel()
		waitServe(t, serveErrCh)
	})

	for _, want := range []int{1, 2} {
		var protocols http.Protocols
		protocols.SetHTTP1(want == 1)
		protocols.SetUnencryptedHTTP2(want == 2)
		recorder := &protoRecorder{next: &http.Transport{Protocols: &protocols}}
		client := numenv1connect.NewPluginLifecycleServiceClient(
			&http.Client{Transport: recorder},
			fmt.Sprintf("http://127.0.0.1:%d", port),
			connect.WithInterceptors(&bearerAuthInterceptor{token: testToken}),
		)
		_, err := client.Ping(t.Context(), connect.NewRequest(&v1.PingRequest{}))
		if err != nil {
			t.Fatalf("Ping over HTTP/%d failed: %v", want, err)
		}
		recorder.mu.Lock()
		if len(recorder.majors) != 1 || recorder.majors[0] != want {
			t.Errorf("response versions = %v, want [%d]", recorder.majors, want)
		}
		recorder.mu.Unlock()
	}
}

// A server that serves on a port runs what AddCloser added when Serve returns.
func TestServerRunsItsClosersWhenServeReturns(t *testing.T) {
	s := New(withPort(0), withToken("closer-token"), withStdout(io.Discard), withStdin(nil))
	closed := 0
	s.AddCloser(func() error { closed++; return nil })
	if _, err := s.Listen(); err != nil {
		t.Fatalf("Listen failed: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := s.ServeContext(ctx); err != nil {
		t.Fatalf("ServeContext: %v", err)
	}
	if closed != 1 {
		t.Fatalf("closers ran %d times, want once", closed)
	}
}

// Run reports an error and terminates with exit code 1 when the mount function fails.
func TestRunExitsOnMountError(t *testing.T) {
	var errBuf bytes.Buffer
	exitCode := run(&errBuf, func(*Server) error {
		return errors.New("mount failed")
	})

	if exitCode != 1 {
		t.Fatalf("exit code = %d, want 1", exitCode)
	}
	if !strings.Contains(errBuf.String(), "server error: mount failed\n") {
		t.Fatalf("stderr = %q, want 'server error: mount failed\\n'", errBuf.String())
	}
}

// Run reports an error and terminates with exit code 1 when serving fails.
func TestRunExitsOnServeError(t *testing.T) {
	var errBuf bytes.Buffer
	exitCode := run(&errBuf, func(*Server) error {
		return nil
	}, withPort(-1), withStdout(io.Discard), withStdin(nil))

	if exitCode != 1 {
		t.Fatalf("exit code = %d, want 1", exitCode)
	}
	if !strings.Contains(errBuf.String(), "server error:") {
		t.Fatalf("stderr = %q, want 'server error:'", errBuf.String())
	}
}

// Run executes cleanly when the server terminates without an error.
func TestRunServesAndTerminatesCleanly(t *testing.T) {
	var errBuf bytes.Buffer
	code := run(&errBuf, func(*Server) error {
		return nil
	}, withPort(0), withStdout(io.Discard), withToken("clean-token"), withStdin(strings.NewReader("")), withSignals())
	if code != 0 {
		t.Fatalf("exit code %d (%s), want 0", code, errBuf.String())
	}
}

// A server reads its auth token from the environment when no token is configured.
func TestServerReadsTokenFromEnvironment(t *testing.T) {
	stdinReader, stdinWriter := io.Pipe()
	token := "env-secret-token"
	t.Setenv(hostcall.PluginTokenEnv, token)
	s := New(
		withPort(0),
		withStdout(io.Discard),
		withStdin(stdinReader),
	)

	port, err := s.Listen()
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- s.Serve()
	}()

	defer func() {
		if err := stdinWriter.Close(); err != nil {
			t.Error(err)
		}
		s.Lifecycle().TriggerShutdown()
		waitServe(t, serveErrCh)
	}()

	client := numenv1connect.NewPluginLifecycleServiceClient(
		http.DefaultClient,
		fmt.Sprintf("http://127.0.0.1:%d", port),
		connect.WithInterceptors(&bearerAuthInterceptor{token: token}),
	)
	_, err = client.Ping(t.Context(), connect.NewRequest(&v1.PingRequest{}))
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

// A server fails to start when the auth token is empty.
func TestServerRejectsEmptyToken(t *testing.T) {
	t.Setenv(hostcall.PluginTokenEnv, "")
	s := New(
		withPort(0),
		withStdout(io.Discard),
		withStdin(nil),
	)
	if err := s.Serve(); err == nil || !strings.Contains(err.Error(), "empty auth token") {
		t.Fatalf("Serve with no token = %v, want empty auth token", err)
	}

}

func waitServe(t *testing.T, serveErrCh <-chan error) {
	t.Helper()
	if err := <-serveErrCh; err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

type errWriter struct{}

var errWriteFailed = errors.New("write failed")

func (errWriter) Write([]byte) (int, error) {
	return 0, errWriteFailed
}

type multiStepStdinReader struct {
	step int
	mode string
}

func (r *multiStepStdinReader) Read(p []byte) (int, error) {
	r.step++
	if r.mode == "zero-nil" {
		return 0, nil
	}
	if r.step == 1 {
		p[0] = 'a'
		return 1, nil
	}
	return 1, io.EOF
}

type failingAcceptListener struct {
	net.Listener
	acceptErr error
}

func (l *failingAcceptListener) Accept() (net.Conn, error) {
	return nil, l.acceptErr
}

type bufSizeReader struct {
	sizes chan int
}

func (r *bufSizeReader) Read(p []byte) (int, error) {
	r.sizes <- len(p)
	return 0, io.EOF
}

func TestRunClosesAndJoinsCloserErrorOnFailedMount(t *testing.T) {
	mountErr := errors.New("mount failed")
	closeErr := errors.New("close failed")
	var errOut bytes.Buffer
	var isStopped atomic.Bool

	code := run(&errOut, func(s *Server) error {
		ctx, cancel := context.WithCancel(t.Context())
		started := make(chan struct{})
		var wg sync.WaitGroup
		wg.Go(func() {
			close(started)
			<-ctx.Done()
			isStopped.Store(true)
		})
		s.AddCloser(func() error {
			cancel()
			wg.Wait()
			return closeErr
		})
		<-started
		return mountErr
	}, withPort(0), withToken("tok"))

	if code != 1 {
		t.Fatalf("run exit code = %d, want 1", code)
	}
	if !isStopped.Load() {
		t.Fatal("background work was still running when run returned")
	}
	output := errOut.String()
	if !strings.Contains(output, mountErr.Error()) || !strings.Contains(output, closeErr.Error()) {
		t.Fatalf("errOut = %q, want both %q and %q", output, mountErr, closeErr)
	}
}

func TestNew_ReadsThePortTheSignalsAndTheDefaultTimeouts(t *testing.T) {
	s := New(withPort(8123), withSignals(os.Interrupt))

	if s.Port() != 8123 {
		t.Errorf("Port() = %d, want 8123", s.Port())
	}
	if len(s.process.Signals) != 1 || s.process.Signals[0] != os.Interrupt {
		t.Errorf("signals = %v, want [interrupt]", s.process.Signals)
	}
	if s.shutdownTimeout != 2*time.Second || s.newHTTPServer().ReadHeaderTimeout != 5*time.Second {
		t.Errorf("default timeouts = %v, %v; want 2s, 5s", s.shutdownTimeout, s.newHTTPServer().ReadHeaderTimeout)
	}
}

func TestNewLinkedHandler_MakesAServerWithoutAPort(t *testing.T) {
	_, err := NewLinkedHandler(map[string]string{tokenVar: "tok"}, func(s *Server) error {
		if s.Port() != 0 {
			t.Errorf("Port() = %d, want 0", s.Port())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRunExitsWithTwoWhenStderrFails(t *testing.T) {
	if code := run(errWriter{}, func(*Server) error { return errors.New("boom") }); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
}

func TestListen_ReturnsTheErrorOfAPortThatCannotBeOpened(t *testing.T) {
	s := New(withPort(-1), withToken("tok"), withStdout(nil), withStdin(nil))

	var opErr *net.OpError
	if port, err := s.Listen(); port != 0 || !errors.As(err, &opErr) {
		t.Errorf("Listen() = %d, %v, want 0 and a *net.OpError", port, err)
	}
	if err := s.Serve(); err == nil || !strings.Contains(err.Error(), "listen on") {
		t.Errorf("Serve() = %v, want the error of the listen", err)
	}
}

func TestListen_ReturnsTheOpenPortOnTheSecondCall(t *testing.T) {
	s := New(withPort(0), withToken("tok"), withStdout(nil), withStdin(nil), withSignals())

	first, err := s.Listen()
	if err != nil || first <= 0 || s.Port() != first {
		t.Fatalf("first Listen() = %d, %v, Port() = %d", first, err, s.Port())
	}
	if second, err := s.Listen(); err != nil || second != first {
		t.Errorf("second Listen() = %d, %v; want %d", second, err, first)
	}
	for _, call := range []string{"first", "second"} {
		if err := s.process.CloseListener(); err != nil {
			t.Errorf("%s CloseListener() = %v", call, err)
		}
	}
}

func TestServeContext_ReturnsTheErrorOfACloser(t *testing.T) {
	s := New(withPort(0), withToken("tok"), withStdout(nil), withStdin(nil), withSignals())
	want := errors.New("closer boom")
	s.AddCloser(func() error { return want })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := s.ServeContext(ctx); !errors.Is(err, want) {
		t.Errorf("ServeContext() = %v, want %v", err, want)
	}
}

func TestServe_ReturnsTheErrorOfWritingTheReadyLine(t *testing.T) {
	s := New(withPort(0), withToken("tok"), withStdout(errWriter{}), withStdin(nil), withSignals())

	if err := s.Serve(); !errors.Is(err, errWriteFailed) {
		t.Errorf("Serve() = %v, want %v", err, errWriteFailed)
	}
}

func openLoopback(t *testing.T) net.Listener {
	t.Helper()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return listener
}

func TestWaitForStop_ReturnsTheErrorOfAFailedAccept(t *testing.T) {
	want := errors.New("accept boom")
	errs := make(chan error, 1)

	serveHTTP(&http.Server{ReadHeaderTimeout: time.Minute}, &failingAcceptListener{Listener: openLoopback(t), acceptErr: want}, errs)

	if served, err := waitForStop(t.Context(), nil, nil, nil, errs); !served || !errors.Is(err, want) {
		t.Errorf("waitForStop() = %v, %v; want true, %v", served, err, want)
	}
}

func TestServeHTTP_ClosesTheErrorsOfAClosedServer(t *testing.T) {
	listener := openLoopback(t)
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	web := &http.Server{ReadHeaderTimeout: time.Minute}
	if err := web.Close(); err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 1)

	serveHTTP(web, listener, errs)

	if err, isOpen := <-errs; isOpen {
		t.Errorf("serveHTTP sent %v, want a closed channel", err)
	}
}

func TestWatchStdin_ReturnsAChannelWithoutAStandardInput(t *testing.T) {
	if New(withStdin(nil)).process.WatchStdin() == nil {
		t.Error("WatchStdin() = nil, want a channel")
	}
}

func TestWatchStdin_ReadsOneByteAtATime(t *testing.T) {
	stdin := &bufSizeReader{sizes: make(chan int, 1)}

	ended := New(withStdin(stdin)).process.WatchStdin()

	if size := <-stdin.sizes; size != 1 {
		t.Errorf("the read buffer has %d bytes, want 1", size)
	}
	<-ended
}

func TestWatchStdin_EndsOnAReadWithoutBytes(t *testing.T) {
	<-New(withStdin(&multiStepStdinReader{mode: "zero-nil"})).process.WatchStdin()
}

func TestWatchStdin_ReadsUntilTheEnd(t *testing.T) {
	stdin := &multiStepStdinReader{mode: "step-eof"}

	<-New(withStdin(stdin)).process.WatchStdin()

	if stdin.step != 2 {
		t.Errorf("WatchStdin read %d times, want 2", stdin.step)
	}
}
