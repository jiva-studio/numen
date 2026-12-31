package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/internal/dispatch"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// A linked handler answers with the token its variables hold, and hands Configure to the server
// it was mounted on.
func TestALinkedHandlerAnswersWithTheTokenOfItsVariables(t *testing.T) {
	var configured map[string]string
	handler, err := NewLinkedHandler(map[string]string{tokenVar: "linked-token"}, func(s *Server) error {
		s.SetUpdateConfig(func(values map[string]string) { configured = values })
		return nil
	})
	if err != nil {
		t.Fatalf("NewLinkedHandler: %v", err)
	}
	web := httptest.NewServer(handler)
	defer web.Close()

	unauthClient := numenv1connect.NewPluginLifecycleServiceClient(web.Client(), web.URL,
		connect.WithInterceptors(&bearerAuthInterceptor{token: "another-token"}))
	_, err = unauthClient.Configure(t.Context(), connect.NewRequest(&v1.ConfigureRequest{}))
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("Configure with another token = %v, want unauthenticated", err)
	}

	client := numenv1connect.NewPluginLifecycleServiceClient(web.Client(), web.URL,
		connect.WithInterceptors(&bearerAuthInterceptor{token: "linked-token"}))
	_, err = client.Configure(t.Context(), connect.NewRequest(&v1.ConfigureRequest{
		Values: map[string]string{"model": "small-model"},
	}))
	if err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if configured["model"] != "small-model" {
		t.Fatalf("configured %v, want model small-model", configured)
	}
}

// A linked handler takes its token from its variables alone.
func TestALinkedHandlerReadsNoTokenFromTheEnvironment(t *testing.T) {
	t.Setenv(hostcall.PluginTokenEnv, "process-token")
	handler, err := NewLinkedHandler(map[string]string{}, func(*Server) error { return nil })
	if err == nil || handler != nil {
		t.Fatalf("NewLinkedHandler with no token = %v, %v; want empty auth token and nil handler", handler, err)
	}
	if !strings.Contains(err.Error(), "empty auth token") {
		t.Fatalf("error = %v, want empty auth token", err)
	}
}

// A mount that fails gives no handler.
func TestALinkedHandlerWhoseMountFailsIsNotMade(t *testing.T) {
	failure := errors.New("the backend cannot start")
	handler, err := NewLinkedHandler(map[string]string{tokenVar: "linked-token"}, func(*Server) error { return failure })
	if !errors.Is(err, failure) || handler != nil {
		t.Fatalf("NewLinkedHandler = %v, %v; want the failure and no handler", handler, err)
	}
}

// The Shutdown RPC runs what the mount added with AddCloser, last added first, once.
func TestALinkedHandlerRunsItsClosersWhenTheHostShutsItDown(t *testing.T) {
	var closed []string
	handler, err := NewLinkedHandler(map[string]string{tokenVar: "linked-token"}, func(s *Server) error {
		s.AddCloser(func() error { closed = append(closed, "first"); return nil })
		s.AddCloser(func() error { closed = append(closed, "second"); return nil })
		return nil
	})
	if err != nil {
		t.Fatalf("NewLinkedHandler: %v", err)
	}
	web := httptest.NewServer(handler)
	defer web.Close()
	client := numenv1connect.NewPluginLifecycleServiceClient(web.Client(), web.URL,
		connect.WithInterceptors(&bearerAuthInterceptor{token: "linked-token"}))

	for range 2 {
		if _, err := client.Shutdown(t.Context(), connect.NewRequest(&v1.ShutdownRequest{})); err != nil {
			t.Fatalf("Shutdown: %v", err)
		}
	}

	if want := []string{"second", "first"}; !slices.Equal(closed, want) {
		t.Fatalf("closed %v, want %v", closed, want)
	}
}

func TestLinkedShutdownWaitsForTheHandler(t *testing.T) {
	started := make(chan struct{})
	finished := make(chan struct{})
	handler, err := NewLinkedHandler(map[string]string{tokenVar: "linked-token"}, func(s *Server) error {
		s.Register("/block", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
			close(finished)
		}))
		s.AddCloser(func() error {
			select {
			case <-finished:
				return nil
			default:
				return errors.New("the closer ran while the handler was blocked")
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	defer web.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	go handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/block", nil))
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("the handler did not start")
	}
	client := numenv1connect.NewPluginLifecycleServiceClient(web.Client(), web.URL,
		connect.WithInterceptors(&bearerAuthInterceptor{token: "linked-token"}))
	if _, err := client.Shutdown(ctx, connect.NewRequest(&v1.ShutdownRequest{})); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

type shutdownClock struct {
	clocktest.Fake
}

func (c *shutdownClock) StartTimer(delay time.Duration) <-chan time.Time {
	tick := c.Fake.StartTimer(delay)
	c.Advance(delay)
	return tick
}

func TestLinkedShutdownRejectsNewCallsWhileTheHandlerFinishes(t *testing.T) {
	timer := &shutdownClock{}
	started := make(chan struct{})
	release := make(chan struct{})
	closed := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	handler, err := NewLinkedHandler(map[string]string{tokenVar: "linked-token"}, func(s *Server) error {
		s.calls = dispatch.New(s.mux, s.closers.close, timer)
		s.Register("/block", http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
			close(started)
			<-release
		}))
		s.Register("/late", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		s.AddCloser(func() error { close(closed); return nil })
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	defer web.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	go handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/block", nil))
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("the handler did not start")
	}
	client := numenv1connect.NewPluginLifecycleServiceClient(web.Client(), web.URL,
		connect.WithInterceptors(&bearerAuthInterceptor{token: "linked-token"}))
	if _, err := client.Shutdown(ctx, connect.NewRequest(&v1.ShutdownRequest{})); err == nil {
		t.Fatal("Shutdown succeeded while the handler was blocked")
	}
	if elapsed := timer.Now().Sub(time.Time{}); elapsed != 2*time.Second {
		t.Fatalf("shutdown waited %v, want 2s", elapsed)
	}
	late := httptest.NewRecorder()
	handler.ServeHTTP(late, httptest.NewRequestWithContext(ctx, http.MethodGet, "/late", nil))
	if late.Code != http.StatusServiceUnavailable {
		t.Fatalf("late call: status %d, want 503", late.Code)
	}
	select {
	case <-closed:
		t.Fatal("the closer ran while the handler was blocked")
	default:
	}
	unblock()
	select {
	case <-closed:
	case <-ctx.Done():
		t.Fatal("the closer did not run after the handler returned")
	}
}

func TestALinkedHandlerWhoseMountFailsClosesWhatItAdded(t *testing.T) {
	closed := false
	_, err := NewLinkedHandler(map[string]string{tokenVar: "linked-token"}, func(s *Server) error {
		s.AddCloser(func() error { closed = true; return nil })
		return errors.New("the backend cannot start")
	})
	if err == nil || !closed {
		t.Fatalf("NewLinkedHandler = %v, closed %v", err, closed)
	}
}

// Close joins the errors of the functions AddCloser added, last added first, and returns the same
// result on a later call.
func TestCloseJoinsTheErrorsOfItsClosers(t *testing.T) {
	first, second := errors.New("first failed"), errors.New("second failed")
	s := New(withPort(0), withToken("close-token"))
	s.AddCloser(func() error { return first })
	s.AddCloser(func() error { return nil })
	s.AddCloser(func() error { return second })

	err := s.Close()

	if !errors.Is(err, first) || !errors.Is(err, second) {
		t.Fatalf("Close = %v, want both closer errors", err)
	}
	if again := s.Close(); again == nil || again.Error() != err.Error() {
		t.Errorf("second Close = %v, want %v", again, err)
	}
}

// A mount that fails returns its error together with the errors of the closers already added.
func TestALinkedHandlerReturnsTheCloseErrorOfAFailedMount(t *testing.T) {
	mountErr, closeErr := errors.New("mount failed"), errors.New("close failed")

	_, err := NewLinkedHandler(map[string]string{tokenVar: "linked-token"}, func(s *Server) error {
		s.AddCloser(func() error { return closeErr })
		return mountErr
	})

	if !errors.Is(err, mountErr) || !errors.Is(err, closeErr) {
		t.Fatalf("err = %v, want the mount and the close error", err)
	}
}

func TestLinkedHostEndpointsAreIsolatedFromTheProcess(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "8100")
	t.Setenv(hostcall.PluginTokenEnv, "process-token")
	process := New()
	linked := func(vars map[string]string) *Server {
		t.Helper()
		var mounted *Server
		if _, err := NewLinkedHandler(vars, func(s *Server) error { mounted = s; return nil }); err != nil {
			t.Fatal(err)
		}
		return mounted
	}
	first := linked(map[string]string{hostcall.HostPortEnv: "8200", tokenVar: "first"})
	second := linked(map[string]string{hostcall.HostPortEnv: "8300", tokenVar: "second"})
	missing := linked(map[string]string{tokenVar: "unconnected"})
	for s, want := range map[*Server]hostcall.Endpoint{
		process: {BaseURL: "http://127.0.0.1:8100", Token: "process-token"},
		first:   {BaseURL: "http://127.0.0.1:8200", Token: "first"},
		second:  {BaseURL: "http://127.0.0.1:8300", Token: "second"},
	} {
		got, err := s.GetHostEndpoint()
		if got != want || err != nil {
			t.Errorf("endpoint = %v, %v; want %v", got, err, want)
		}
	}
	if _, err := missing.GetHostEndpoint(); !errors.Is(err, hostcall.ErrNoHost) {
		t.Errorf("missing registered address = %v, want ErrNoHost", err)
	}
}
