package listing

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdkclock "github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/agents"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/acpclient"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/ports"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type stubProcess struct {
	out        chan []byte
	closed     chan struct{}
	sessionRes string
	closeErr   error
}

func newStubProcess(sessionRes string, closeErr error) *stubProcess {
	return &stubProcess{
		out:        make(chan []byte, 8),
		closed:     make(chan struct{}),
		sessionRes: sessionRes,
		closeErr:   closeErr,
	}
}

func (p *stubProcess) Dir() string    { return "/tmp" }
func (p *stubProcess) Stderr() string { return "" }

func (p *stubProcess) Send(line []byte) error {
	var msg struct {
		ID     int    `json:"id"`
		Method string `json:"method"`
	}
	if err := json.Unmarshal(line, &msg); err != nil {
		return err
	}
	switch msg.Method {
	case "initialize":
		p.out <- []byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{}}}`)
	case "session/new":
		p.out <- []byte(`{"jsonrpc":"2.0","id":2,"result":` + p.sessionRes + `}`)
	}
	return nil
}

func (p *stubProcess) Receive() ([]byte, error) {
	select {
	case line := <-p.out:
		return line, nil
	case <-p.closed:
		return nil, io.EOF
	}
}

func (p *stubProcess) Close() error {
	select {
	case <-p.closed:
	default:
		close(p.closed)
	}
	return p.closeErr
}

type stubLauncher struct {
	calls atomic.Int32
	fn    func(ctx context.Context, program string, command []string) (ports.Process, error)
}

func (l *stubLauncher) Launch(ctx context.Context, program string, command []string) (ports.Process, error) {
	l.calls.Add(1)
	return l.fn(ctx, program, command)
}

func modelsOf(launcher ports.Launcher) Models {
	return acpclient.NewClient(launcher, sdkclock.System{})
}

func TestNewRequiresLauncherAndClock(t *testing.T) {
	launcher := &stubLauncher{}
	clock := newFakeClock()

	if _, err := New(nil, clock, false); err == nil {
		t.Fatal("New(nil launcher) = nil, want error")
	}
	if _, err := New(modelsOf(launcher), nil, false); err == nil {
		t.Fatal("New(nil clock) = nil, want error")
	}
	if _, err := New(nil, nil, false); err == nil {
		t.Fatal("New(nil, nil) = nil, want error")
	}
	lister, err := New(modelsOf(launcher), clock, false)
	if err != nil {
		t.Fatalf("New(valid) = %v, want nil", err)
	}
	if lister == nil {
		t.Fatal("New(valid) returned nil lister")
	}
}

func TestGetListingReadsAndCachesModels(t *testing.T) {
	const sessionResult = `{
		"sessionId": "s1",
		"configOptions": [
			{
				"id": "model",
				"category": "model",
				"type": "select",
				"currentValue": "m1",
				"options": [{"value": "m1", "name": "Model One"}, {"value": "m2", "name": "Model Two"}]
			},
			{
				"id": "thought",
				"category": "thought_level",
				"type": "select",
				"currentValue": "high",
				"options": [{"value": "low", "name": "Low"}, {"value": "high", "name": "High"}]
			}
		]
	}`

	launcher := &stubLauncher{
		fn: func(context.Context, string, []string) (ports.Process, error) {
			return newStubProcess(sessionResult, nil), nil
		},
	}
	clock := newFakeClock()
	lister, err := New(modelsOf(launcher), clock, false)
	if err != nil {
		t.Fatal(err)
	}

	agent := agents.Agent{Type: "acp", Command: []string{"fake-agent"}}
	first := lister.GetListing(t.Context(), agent)
	if first.Current != "m1" || len(first.Models) != 2 || first.Level != "high" || len(first.Levels) != 2 {
		t.Fatalf("first GetListing = %+v, want 2 models (current m1) and 2 levels (current high)", first)
	}

	second := lister.GetListing(t.Context(), agent)
	if second.Current != "m1" || len(second.Models) != 2 {
		t.Fatalf("second GetListing = %+v, want cached models", second)
	}
	if got := launcher.calls.Load(); got != 1 {
		t.Fatalf("launcher calls = %d, want 1 (cached)", got)
	}
}

func TestGetListingReturnsEmptyOnOpenFailureAndBacksOff(t *testing.T) {
	launcher := &stubLauncher{
		fn: func(context.Context, string, []string) (ports.Process, error) {
			return nil, errors.New("launch failed")
		},
	}
	clock := newFakeClock()
	lister, err := New(modelsOf(launcher), clock, false)
	if err != nil {
		t.Fatal(err)
	}

	agent := agents.Agent{Type: "acp", Command: []string{"missing-agent"}}
	got := lister.GetListing(t.Context(), agent)
	if len(got.Models) != 0 || got.Current != "" {
		t.Fatalf("GetListing on failure = %+v, want empty", got)
	}

	// Second call within failureBackoff should not relaunch.
	clock.advance(5 * time.Second)
	got = lister.GetListing(t.Context(), agent)
	if len(got.Models) != 0 {
		t.Fatalf("GetListing during backoff = %+v, want empty", got)
	}
	if calls := launcher.calls.Load(); calls != 1 {
		t.Fatalf("launcher calls = %d, want 1 during backoff", calls)
	}
}

func TestGetListingJoinsCloseError(t *testing.T) {
	errClose := errors.New("close failed")
	launcher := &stubLauncher{
		fn: func(context.Context, string, []string) (ports.Process, error) {
			return newStubProcess(`{"sessionId":"s1","models":{"currentModelId":"m1","availableModels":[{"modelId":"m1","name":"M1"}]}}`, errClose), nil
		},
	}
	clock := newFakeClock()
	lister, err := New(modelsOf(launcher), clock, false)
	if err != nil {
		t.Fatal(err)
	}

	agent := agents.Agent{Type: "acp", Command: []string{"close-err-agent"}}
	_, readErr := lister.readListing(t.Context(), agent)
	if !errors.Is(readErr, errClose) {
		t.Fatalf("readListing error = %v, want %v", readErr, errClose)
	}
}

func TestGetListingAsyncModeReturnsEmptyThenPopulates(t *testing.T) {
	started := make(chan struct{})
	proceed := make(chan struct{})
	launcher := &stubLauncher{
		fn: func(context.Context, string, []string) (ports.Process, error) {
			close(started)
			<-proceed
			return newStubProcess(`{"sessionId":"s1","models":{"currentModelId":"m1","availableModels":[{"modelId":"m1","name":"M1"}]}}`, nil), nil
		},
	}
	clock := newFakeClock()
	lister, err := New(modelsOf(launcher), clock, true)
	if err != nil {
		t.Fatal(err)
	}

	agent := agents.Agent{Type: "acp", Command: []string{"async-agent"}}
	first := lister.GetListing(t.Context(), agent)
	if len(first.Models) != 0 {
		t.Fatalf("async first GetListing = %+v, want empty", first)
	}

	<-started
	// Switch to synchronous mode so the next GetListing joins the in-flight load deterministically.
	lister.listings.SetAsync(false)
	close(proceed)

	second := lister.GetListing(t.Context(), agent)
	if len(second.Models) != 1 || second.Current != "m1" {
		t.Fatalf("async second GetListing = %+v, want m1", second)
	}
	if calls := launcher.calls.Load(); calls != 1 {
		t.Fatalf("launcher calls = %d, want 1", calls)
	}
}
