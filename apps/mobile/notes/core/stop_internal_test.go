package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
)

func TestStopWithNothingRunningDoesNothing(t *testing.T) {
	core := NewCore()
	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
}

func TestStopEndsTheServerAndFreesTheCoreToStartAgain(t *testing.T) {
	core := NewCore()
	read := captureStderr(t)
	dir := t.TempDir()
	port := startIn(t, core, dir)
	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
	if got := core.Port(); got != 0 {
		t.Errorf("Port() = %d after stopping", got)
	}
	if conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
		t.Errorf("port %d still answers after stopping", port)
	}
	again, err := core.Start(dir)
	if err != nil {
		t.Fatalf("starting after stopping: %v", err)
	}
	if again == 0 || core.Port() != again {
		t.Errorf("started again on %d with core.Port() = %d", again, core.Port())
	}
	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
	// Stop returns once the serve has ended, and a server Stop shut down ends with http.ErrServerClosed, which
	// reports no failure.
	if failure := getFailureLines(read()); len(failure) > 0 {
		t.Errorf("stopping was reported as a failure: %q", failure)
	}
}

func getFailureLines(output string) []string {
	var failure []string
	for line := range strings.SplitSeq(output, "\n") {
		if strings.HasPrefix(line, "numen:") && !isProgressLine(line) {
			failure = append(failure, line)
		}
	}
	return failure
}

func isProgressLine(line string) bool {
	count, found := strings.CutPrefix(line, "numen: ")
	if !found {
		return false
	}
	digits, found := strings.CutSuffix(count, " notes")
	if !found || digits == "" {
		return false
	}
	return strings.Trim(digits, "0123456789") == ""
}

func TestStop_CancelsCoreContext(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	core.mu.Lock()
	cancel := core.running.stop
	canceled := false
	core.running.stop = func() {
		canceled = true
		cancel()
	}
	core.mu.Unlock()
	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
	if !canceled {
		t.Error("stopping left what the core runs under standing")
	}
}

// refusingListener is a listener that reports its close as failed, once the
// server using it is accepting on it.
type refusingListener struct {
	net.Listener
	err      error
	accepted chan struct{}
	once     *sync.Once
}

func (l refusingListener) Accept() (net.Conn, error) {
	l.once.Do(func() { close(l.accepted) })
	return l.Listener.Accept()
}

func (l refusingListener) Close() error {
	return errors.Join(l.err, l.Listener.Close())
}

func TestStopAnswersTheErrorOfAServerThatWillNotClose(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	var listenConfig net.ListenConfig
	inner, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closeErr := errors.New("the listener will not close")
	accepted := make(chan struct{})
	stubborn := &http.Server{ReadHeaderTimeout: time.Minute}
	go func() {
		if err := stubborn.Serve(refusingListener{inner, closeErr, accepted, &sync.Once{}}); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	}()
	<-accepted

	core.mu.Lock()
	live := core.running.server
	core.running.server = stubborn
	core.mu.Unlock()
	// Stop waits for the serve of the core to end, and only the server it was swapped for is shut down by Stop.
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}

	if err := core.Stop(); !errors.Is(err, closeErr) {
		t.Errorf("Stop() = %v, want the error of closing the server", err)
	}
	if core.Port() != 0 {
		t.Errorf("a core that was stopped listens on %d", core.Port())
	}
}

type refusingCloser struct {
	err error
}

func (c refusingCloser) Execute(context.Context) error { return c.err }

func (refusingCloser) Leave(context.Context) error { return nil }

func TestStopAnswersTheErrorOfAWindowThatWillNotClose(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	closeErr := errors.New("the window will not close")

	core.mu.Lock()
	live := core.running.opened
	core.running.opened = editor.NewInstallation(nil, editor.Lifecycle{Close: refusingCloser{closeErr}}, nil, nil)
	core.mu.Unlock()
	t.Cleanup(func() {
		if err := live.Close(); err != nil {
			t.Error(err)
		}
	})

	if err := core.Stop(); !errors.Is(err, closeErr) {
		t.Errorf("Stop() = %v, want the error of closing the window", err)
	}
}

func TestStop_DrainsInFlightRequestBeforeClosing(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())

	started := make(chan struct{})
	release := make(chan struct{})
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	draining := &http.Server{
		ReadHeaderTimeout: readHeaderTimeout,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(started)
			<-release
			w.WriteHeader(http.StatusOK)
			if _, writeErr := w.Write([]byte("drained")); writeErr != nil {
				t.Errorf("write response: %v", writeErr)
			}
		}),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- draining.Serve(listener) }()

	core.mu.Lock()
	live := core.running.server
	core.running.server = draining
	core.mu.Unlock()
	// Stop waits for the serve of the core to end, and only the server it was swapped for is shut down by Stop.
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}

	type responseResult struct {
		status int
		body   string
		err    error
	}
	reqDone := make(chan responseResult, 1)
	go func() {
		req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil)
		if reqErr != nil {
			reqDone <- responseResult{err: reqErr}
			return
		}
		res, doErr := http.DefaultClient.Do(req)
		if doErr != nil {
			reqDone <- responseResult{err: doErr}
			return
		}
		body, readErr := io.ReadAll(res.Body)
		closeErr := res.Body.Close()
		reqDone <- responseResult{status: res.StatusCode, body: string(body), err: errors.Join(readErr, closeErr)}
	}()

	<-started

	stopDone := make(chan error, 1)
	go func() { stopDone <- core.Stop() }()

	// Shutdown closes the listener before waiting for active requests to finish.
	dialCtx, cancelDial := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancelDial()
	dialer := &net.Dialer{Timeout: 50 * time.Millisecond}
	for dialCtx.Err() == nil {
		conn, dialErr := dialer.DialContext(dialCtx, "tcp", listener.Addr().String())
		if dialErr != nil {
			break
		}
		if closeErr := conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}

	close(release)

	if err := <-stopDone; err != nil {
		t.Fatalf("Stop() = %v, want nil", err)
	}
	result := <-reqDone
	if result.err != nil {
		t.Fatalf("in-flight request failed: %v", result.err)
	}
	if result.status != http.StatusOK || result.body != "drained" {
		t.Errorf("in-flight response = (%d, %q), want (200, \"drained\")", result.status, result.body)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		t.Errorf("Serve() = %v, want http.ErrServerClosed", err)
	}
}

func TestShutdownServer_FallsBackToCloseWhenContextExpires(t *testing.T) {
	started := make(chan struct{})
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	stuck := &http.Server{
		ReadHeaderTimeout: readHeaderTimeout,
		Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			close(started)
			<-block
		}),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- stuck.Serve(listener) }()

	reqErr := make(chan error, 1)
	go func() {
		req, buildErr := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil)
		if buildErr != nil {
			reqErr <- buildErr
			return
		}
		res, doErr := http.DefaultClient.Do(req)
		if doErr != nil {
			reqErr <- doErr
			return
		}
		reqErr <- res.Body.Close()
	}()

	<-started

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := shutdownServer(ctx, stuck); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("shutdownServer() = %v, want context.DeadlineExceeded", err)
	}
	if err := <-reqErr; err == nil {
		t.Error("in-flight request succeeded after shutdown timeout, want forced close error")
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		t.Errorf("Serve() = %v, want http.ErrServerClosed", err)
	}
}

func TestStopAnswersTheErrorOfPluginsThatWillNotStop(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	stopErr := errors.New("the plugins will not stop")

	core.mu.Lock()
	stopPlugins := core.running.stopPlugins
	core.running.stopPlugins = func(ctx context.Context) error { return errors.Join(stopErr, stopPlugins(ctx)) }
	core.mu.Unlock()

	if err := core.Stop(); !errors.Is(err, stopErr) {
		t.Errorf("Stop() = %v, want the error of stopping the plugins", err)
	}
}

func TestStopWaitsForASuspendInProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entered := make(chan struct{})
		release := make(chan struct{})
		plugin := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			close(entered)
			<-release
		})
		var isStopped atomic.Bool
		core := &Core{running: &runningCore{
			lifecycles: []lifecycleCall{{handler: plugin, service: lifecycleService}},
			server:     &http.Server{ReadHeaderTimeout: readHeaderTimeout},
			stop:       func() { isStopped.Store(true) },
			opened:     editor.NewInstallation(nil, editor.Lifecycle{Close: refusingCloser{}}, nil, nil),
			audio:      newAudioInput(),
		}}

		suspended := make(chan error, 1)
		go func() { suspended <- core.Suspend() }()
		<-entered
		stopDone := make(chan error, 1)
		go func() { stopDone <- core.Stop() }()
		synctest.Wait()
		select {
		case err := <-stopDone:
			close(release)
			t.Fatalf("Stop() = %v while a suspend was in progress, want Stop to wait", err)
		default:
		}
		if isStopped.Load() {
			t.Error("the core stopped while a suspend was in progress")
		}

		close(release)
		if err := <-suspended; err != nil {
			t.Fatalf("Suspend() = %v", err)
		}
		if err := <-stopDone; err != nil {
			t.Fatalf("Stop() = %v", err)
		}
		if !isStopped.Load() {
			t.Error("Stop returned without stopping the core")
		}
	})
}

type recordingCloser struct {
	order *[]string
}

func (c recordingCloser) Execute(context.Context) error {
	*c.order = append(*c.order, "vault")
	return nil
}

func (c recordingCloser) Leave(context.Context) error {
	*c.order = append(*c.order, "leave")
	return nil
}

// The plugins take the changes still queued for them when they stop, and a plugin such as Taxonomy reads them from
// the change feed of the vault.
func TestStopStopsThePluginsBeforeItClosesTheVault(t *testing.T) {
	var order []string
	core := &Core{running: &runningCore{
		server: &http.Server{ReadHeaderTimeout: readHeaderTimeout},
		stop:   func() {},
		opened: editor.NewInstallation(nil, editor.Lifecycle{Close: recordingCloser{order: &order}}, nil, nil),
		stopPlugins: func(context.Context) error {
			order = append(order, "plugins")
			return nil
		},
		audio: newAudioInput(),
	}}

	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
	if !slices.Equal(order, []string{"leave", "plugins", "vault"}) {
		t.Errorf("Stop closed %v, want the plugins stopped before the vault closes", order)
	}
}
