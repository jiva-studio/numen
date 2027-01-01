package task

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/acpclient"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/toolarguments"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/ports"
)

type stubSettings struct {
	timeout time.Duration
}

func (s stubSettings) RequestTimeout() time.Duration { return s.timeout }

type stubToolsHost struct {
	mu       sync.Mutex
	listed   []*tools.ToolInfo
	listErr  error
	calls    []tools.Call
	invokeFn func(ctx context.Context, call tools.Call) (*tools.CallResponse, error)
}

func (h *stubToolsHost) ListTools(context.Context) (tools.ToolList, error) {
	if h.listErr != nil {
		return tools.ToolList{}, h.listErr
	}
	return tools.ToolList{Tools: h.listed}, nil
}

func (h *stubToolsHost) InvokeTool(ctx context.Context, call tools.Call) (*tools.CallResponse, error) {
	h.mu.Lock()
	h.calls = append(h.calls, call)
	fn := h.invokeFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, call)
	}
	return &tools.CallResponse{Result: &tools.CallResult{Text: "ok"}}, nil
}

type stubToolServer struct {
	mu          sync.Mutex
	serveErr    error
	lastListed  []*tools.ToolInfo
	lastInvoke  Invoke
	lastServed  *fakeServedTools
	servedClose error
}

func (s *stubToolServer) Serve(_ context.Context, listed []*tools.ToolInfo, invoke Invoke) (ServedTools, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.serveErr != nil {
		return nil, s.serveErr
	}
	s.lastListed = listed
	s.lastInvoke = invoke
	served := &fakeServedTools{url: "http://127.0.0.1:9999/mcp", token: "tok", closeErr: s.servedClose}
	s.lastServed = served
	return served, nil
}

type stubACPProcess struct {
	canResume    bool
	resumeID     string
	out          chan []byte
	closed       chan struct{}
	closeErr     error
	sessionRes   string
	promptErr    bool
	setModelErr  bool
	setReasonErr bool
	hangPrompt   bool
	onPrompt     func(p *stubACPProcess, id int, params json.RawMessage)
}

func newStubACPProcess() *stubACPProcess {
	return &stubACPProcess{
		out:        make(chan []byte, 16),
		closed:     make(chan struct{}),
		sessionRes: `{"sessionId":"s1","configOptions":[{"id":"model","category":"model","type":"select","currentValue":"m1","options":[{"value":"m1","name":"M1"},{"value":"m2","name":"M2"}]},{"id":"thought","category":"thought_level","type":"select","currentValue":"low","options":[{"value":"low","name":"Low"},{"value":"high","name":"High"}]}]}`,
	}
}

func (p *stubACPProcess) Dir() string    { return "/tmp" }
func (p *stubACPProcess) Stderr() string { return "" }

func (p *stubACPProcess) Send(line []byte) error {
	var msg struct {
		ID     int             `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(line, &msg); err != nil {
		return err
	}
	switch msg.Method {
	case "initialize":
		p.out <- []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":1,"agentCapabilities":{"sessionCapabilities":{"resume":%t},"mcpCapabilities":{"http":true}}}}`, msg.ID, p.canResume))
	case "session/resume":
		var input struct {
			SessionID string `json:"sessionId"`
		}
		if err := json.Unmarshal(msg.Params, &input); err != nil {
			return err
		}
		p.resumeID = input.SessionID
		p.out <- []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":%s}`, msg.ID, p.sessionRes))
	case "session/new":
		p.out <- []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":%s}`, msg.ID, p.sessionRes))
	case "session/set_config_option":
		var cfg struct {
			ConfigID string `json:"configId"`
		}
		if err := json.Unmarshal(msg.Params, &cfg); err != nil {
			return err
		}
		if cfg.ConfigID == "model" && p.setModelErr {
			p.out <- []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"error":{"code":-1,"message":"bad model"}}`, msg.ID))
			return nil
		}
		if cfg.ConfigID == "thought" && p.setReasonErr {
			p.out <- []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"error":{"code":-1,"message":"bad reasoning"}}`, msg.ID))
			return nil
		}
		p.out <- []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{}}`, msg.ID))
	case "session/prompt":
		if p.hangPrompt {
			return nil
		}
		if p.promptErr {
			p.out <- []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"error":{"code":-1,"message":"prompt failed"}}`, msg.ID))
			return nil
		}
		if p.onPrompt != nil {
			p.onPrompt(p, msg.ID, msg.Params)
			return nil
		}
		p.out <- []byte(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"hello"}}}}`)
		p.out <- []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"stopReason":"end_turn"}}`, msg.ID))
	case "session/cancel":
		// Cancel notification; if hanging, answer pending prompt as canceled.
		if p.hangPrompt {
			p.out <- []byte(`{"jsonrpc":"2.0","id":3,"result":{"stopReason":"canceled"}}`)
		}
	}
	return nil
}

func (p *stubACPProcess) Receive() ([]byte, error) {
	select {
	case line := <-p.out:
		return line, nil
	case <-p.closed:
		return nil, io.EOF
	}
}

func (p *stubACPProcess) Close() error {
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

func (l *stubLauncher) OpenSession(ctx context.Context, start acp.Start) (ports.Session, error) {
	return acpclient.NewClient(l, clock.System{}).OpenSession(ctx, start)
}

func (l *stubLauncher) Launch(ctx context.Context, program string, command []string) (ports.Process, error) {
	l.calls.Add(1)
	return l.fn(ctx, program, command)
}

func openStubSession(t *testing.T, proc *stubACPProcess) ports.Session {
	t.Helper()
	if proc == nil {
		proc = newStubACPProcess()
	}
	launcher := &stubLauncher{
		fn: func(context.Context, string, []string) (ports.Process, error) {
			return proc, nil
		},
	}
	sess, err := launcher.OpenSession(t.Context(), acp.Start{Command: []string{"fake-agent"}})
	if err != nil {
		t.Fatalf("OpenSession = %v", err)
	}
	return sess
}

func okLookPath(program string) (string, error) { return "/usr/bin/" + program, nil }

func TestNewRequiresDependencies(t *testing.T) {
	launcher := &stubLauncher{}
	server := &stubToolServer{}
	clk := newFakeClock()
	cfg := stubSettings{}

	cases := []Dependencies{
		{ToolServer: server, Arguments: toolarguments.Codec{}, Clock: clk, Settings: cfg},
		{Sessions: launcher, Clock: clk, Settings: cfg},
		{Sessions: launcher, ToolServer: server, Arguments: toolarguments.Codec{}, Settings: cfg},
		{Sessions: launcher, ToolServer: server, Arguments: toolarguments.Codec{}, Clock: clk},
		{Sessions: launcher, ToolServer: server, Clock: clk, Settings: cfg},
	}
	for _, deps := range cases {
		if _, err := New(deps); err == nil {
			t.Errorf("New(%+v) = nil, want error", deps)
		}
	}
	r, err := New(Dependencies{Sessions: launcher, ToolServer: server, Arguments: toolarguments.Codec{}, Clock: clk, Settings: cfg})
	if err != nil || r == nil {
		t.Fatalf("New(valid) = (%v, %v)", r, err)
	}
}

func TestGetOpenLimit(t *testing.T) {
	rDefault, err := New(Dependencies{
		Sessions: &stubLauncher{}, ToolServer: &stubToolServer{}, Arguments: toolarguments.Codec{}, Clock: newFakeClock(), Settings: stubSettings{timeout: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := rDefault.getOpenLimit(); got != defaultOpenLimit {
		t.Fatalf("default getOpenLimit = %v, want %v", got, defaultOpenLimit)
	}

	rCustom, err := New(Dependencies{
		Sessions: &stubLauncher{}, ToolServer: &stubToolServer{}, Arguments: toolarguments.Codec{}, Clock: newFakeClock(), Settings: stubSettings{timeout: 30 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := rCustom.getOpenLimit(); got != 30*time.Second {
		t.Fatalf("custom getOpenLimit = %v, want 30s", got)
	}
}

func TestReadFailureBranches(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := readFailure(canceledCtx, errors.New("other")); !errors.Is(got, context.Canceled) {
		t.Fatalf("canceled ctx = %v, want context.Canceled", got)
	}

	tryNextErr := connection.NewTryNextError(connection.ReasonUnavailable, 0)
	if got := readFailure(t.Context(), tryNextErr); !errors.Is(got, tryNextErr) {
		t.Fatalf("TryNext passthrough = %v, want %v", got, tryNextErr)
	}

	stopErr := connection.NewStopError(connection.ReasonInvalidRequest)
	if got := readFailure(t.Context(), stopErr); !errors.Is(got, stopErr) {
		t.Fatalf("Stop passthrough = %v, want %v", got, stopErr)
	}

	if got := readFailure(t.Context(), errClosed); !connection.IsStop(got) {
		t.Fatalf("errClosed = %v, want StopError", got)
	}

	if _, ok := connection.IsTryNext(readFailure(t.Context(), errors.New("boom"))); !ok {
		t.Fatal("generic error should map to TryNextError")
	}
}

func TestRunTaskProgramLookupErrors(t *testing.T) {
	r, err := New(Dependencies{
		Sessions:   &stubLauncher{},
		LookPath:   func(string) (string, error) { return "", errors.New("not found") },
		ToolServer: &stubToolServer{}, Arguments: toolarguments.Codec{},
		Clock:    newFakeClock(),
		Settings: stubSettings{},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Empty program -> ErrNoProgram -> StopError.
	_, err = r.RunTask(t.Context(), connection.Call{Type: "acp", Fields: map[string]string{"program": "  "}}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
	if !connection.IsStop(err) || err.Error() != connection.ReasonInvalidRequest.String() {
		t.Fatalf("empty program err = %v, want a stop for an invalid request", err)
	}

	// Missing binary -> TryNextError.
	_, err = r.RunTask(t.Context(), connection.Call{Type: "acp", Fields: map[string]string{"program": "missing"}}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
	if _, ok := connection.IsTryNext(err); !ok {
		t.Fatalf("missing program err = %v, want TryNextError", err)
	}
}

type savedSessions struct{ data []byte }

func (s *savedSessions) ReadCache(context.Context, string) ([]byte, bool, error) {
	return s.data, s.data != nil, nil
}

func (s *savedSessions) WriteCache(_ context.Context, _ string, data []byte) error {
	s.data = data
	return nil
}

func TestRestoringAnIdleConversationSendsOnlyTheNextQuestion(t *testing.T) {
	for _, canResume := range []bool{true, false} {
		clk := newFakeClock()
		cache := &savedSessions{}
		var process *stubACPProcess
		var prompts []string
		launcher := &stubLauncher{fn: func(context.Context, string, []string) (ports.Process, error) {
			process = newStubACPProcess()
			process.canResume = canResume
			process.onPrompt = func(p *stubACPProcess, id int, params json.RawMessage) {
				prompts = append(prompts, string(params))
				p.out <- []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"stopReason":"end_turn"}}`, id))
			}
			return process, nil
		}}
		runner, err := New(Dependencies{
			Sessions: launcher, LookPath: okLookPath, ToolServer: &stubToolServer{},
			Clock: clk, Settings: stubSettings{}, Arguments: toolarguments.Codec{},
			Bindings: contract.NewSessionStore(func(string) host.CacheStore { return cache }),
		})
		if err != nil {
			t.Fatal(err)
		}
		call := connection.Call{Type: "acp", ConnectionID: "connection", Fields: map[string]string{"program": "agent"}}
		request := &contract.TaskRequest{VaultId: "vault", Conversation: "chat", Prompt: "first", SavedTurn: &contract.SavedTurn{AnswerId: "one"}}
		send := func(*contract.TaskFrame) error { return nil }
		if _, err := runner.RunTask(t.Context(), call, request, send); err != nil {
			t.Fatal(err)
		}
		clk.advance(idleLimit)
		if err := runner.CloseIdle(t.Context()); err != nil {
			t.Fatal(err)
		}
		request = &contract.TaskRequest{VaultId: "vault", Conversation: "chat", Prompt: "second",
			SavedTurn: &contract.SavedTurn{ParentId: "one", AnswerId: "two"},
			History:   []*contract.HistoryMessage{{Role: contract.HistoryRole_HISTORY_ROLE_PERSON, Text: "first"}},
		}
		if _, err := runner.RunTask(t.Context(), call, request, send); err != nil {
			t.Fatal(err)
		}
		if len(prompts) != 2 || !strings.Contains(prompts[1], "second") {
			t.Fatalf("prompts = %q", prompts)
		}
		if canResume && (process.resumeID != "s1" || strings.Contains(prompts[1], "first")) {
			t.Fatalf("resume ID = %q, prompt = %q", process.resumeID, prompts[1])
		}
		if !canResume && (process.resumeID != "" || !strings.Contains(prompts[1], "first")) {
			t.Fatalf("fresh session prompt = %q", prompts[1])
		}
		if err := runner.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunTaskHappyPathToolsScopeAndSessionReuse(t *testing.T) {
	host := &stubToolsHost{
		listed: []*tools.ToolInfo{
			{Name: "z_tool", Title: "Z", Effect: tools.ReadOnly, Instructions: []string{"Rule Z."}},
			{Name: "a_tool", Title: "A", Effect: tools.ReadWrite, Instructions: []string{"Rule A.", "Rule Z."}},
		},
	}
	server := &stubToolServer{}
	launcher := &stubLauncher{
		fn: func(context.Context, string, []string) (ports.Process, error) {
			return newStubACPProcess(), nil
		},
	}
	clk := newFakeClock()
	r, err := New(Dependencies{
		Sessions:   launcher,
		LookPath:   okLookPath,
		Tools:      host,
		ToolServer: server, Arguments: toolarguments.Codec{},
		Clock:    clk,
		Settings: stubSettings{},
	})
	if err != nil {
		t.Fatal(err)
	}

	call := connection.Call{
		ConnectionID: "conn-1",
		Type:         "acp",
		Fields:       map[string]string{"program": "agent"},
		Options: map[string]string{
			llm.OptionModel:     "m2",
			llm.OptionReasoning: "high",
		},
	}
	req := &contract.TaskRequest{
		Conversation: "chat-1",
		VaultId:      "vault-1",
		ToolContext:  map[string]string{"note": "a.md"},
		Prompt:       "first prompt",
	}

	var frames []*contract.TaskFrame
	done, err := r.RunTask(t.Context(), call, req, func(f *contract.TaskFrame) error {
		frames = append(frames, f)
		return nil
	})
	if err != nil {
		t.Fatalf("first RunTask = %v", err)
	}
	if done.GetStopReason() != contract.StopReason_STOP_REASON_END_TURN {
		t.Fatalf("stopReason = %v, want END_TURN", done.GetStopReason())
	}
	if len(frames) != 1 || frames[0].GetAgentMessageChunk().GetText() != "hello" {
		t.Fatalf("frames = %+v, want single 'hello' chunk", frames)
	}

	// Verify Serve received tools sorted by name.
	var names []string
	for _, info := range server.lastListed {
		names = append(names, info.GetName())
	}
	if !slices.Equal(names, []string{"a_tool", "z_tool"}) {
		t.Fatalf("served tool order = %v, want [a_tool z_tool]", names)
	}

	// Invoke the served callback and verify scope propagation.
	if _, err := server.lastInvoke(t.Context(), "a_tool", []byte(`{"x":1}`)); err != nil {
		t.Fatalf("invoke = %v", err)
	}
	if len(host.calls) != 1 || host.calls[0].VaultID != "vault-1" || host.calls[0].ConnectionID != "conn-1" ||
		!maps.Equal(host.calls[0].Context, map[string]string{"note": "a.md"}) {
		t.Fatalf("host.calls = %+v", host.calls)
	}

	// Second turn on same conversation reuses the session (launcher called only once).
	if _, err := r.RunTask(t.Context(), call, &contract.TaskRequest{Conversation: "chat-1", VaultId: "vault-1", Prompt: "second"}, func(*contract.TaskFrame) error { return nil }); err != nil {
		t.Fatalf("second RunTask = %v", err)
	}
	if got := launcher.calls.Load(); got != 1 {
		t.Fatalf("launcher calls = %d, want 1", got)
	}

	// CloseIdle closes the session once it is idle.
	clk.advance(31 * time.Minute)
	if err := r.CloseIdle(t.Context()); err != nil {
		t.Fatalf("CloseIdle(late) = %v", err)
	}
	if server.lastServed.closedCount() != 1 {
		t.Fatalf("served closedCount = %d, want 1", server.lastServed.closedCount())
	}

	// Close runner and verify subsequent RunTask returns StopError.
	if err := r.Close(t.Context()); err != nil {
		t.Fatalf("Close = %v", err)
	}
	if _, err := r.RunTask(t.Context(), call, req, func(*contract.TaskFrame) error { return nil }); !connection.IsStop(err) {
		t.Fatalf("RunTask after Close = %v, want StopError", err)
	}
}

func TestRunTaskOpenAndTurnFailures(t *testing.T) {
	baseCall := connection.Call{
		ConnectionID: "conn-1",
		Type:         "acp",
		Fields:       map[string]string{"program": "agent"},
	}

	t.Run("ListTools error returns StopError", func(t *testing.T) {
		r, err := New(Dependencies{
			Sessions:   &stubLauncher{},
			LookPath:   okLookPath,
			Tools:      &stubToolsHost{listErr: errors.New("list failed")},
			ToolServer: &stubToolServer{}, Arguments: toolarguments.Codec{},
			Clock:    newFakeClock(),
			Settings: stubSettings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.RunTask(t.Context(), baseCall, &contract.TaskRequest{Conversation: "c1", Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
		if !connection.IsStop(err) {
			t.Fatalf("err = %v, want StopError", err)
		}
	})

	t.Run("ToolServer.Serve error returns StopError", func(t *testing.T) {
		r, err := New(Dependencies{
			Sessions:   &stubLauncher{},
			LookPath:   okLookPath,
			Tools:      &stubToolsHost{listed: []*tools.ToolInfo{{Name: "t1"}}},
			ToolServer: &stubToolServer{serveErr: errors.New("bind failed")},
			Arguments:  toolarguments.Codec{},
			Clock:      newFakeClock(),
			Settings:   stubSettings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.RunTask(t.Context(), baseCall, &contract.TaskRequest{Conversation: "c1", Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
		if !connection.IsStop(err) {
			t.Fatalf("err = %v, want StopError", err)
		}
	})

	t.Run("acp.Open error closes served tools and returns TryNextError", func(t *testing.T) {
		server := &stubToolServer{}
		r, err := New(Dependencies{
			Sessions: &stubLauncher{fn: func(context.Context, string, []string) (ports.Process, error) {
				return nil, errors.New("spawn failed")
			}},
			LookPath:   okLookPath,
			Tools:      &stubToolsHost{listed: []*tools.ToolInfo{{Name: "t1"}}},
			ToolServer: server, Arguments: toolarguments.Codec{},
			Clock:    newFakeClock(),
			Settings: stubSettings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.RunTask(t.Context(), baseCall, &contract.TaskRequest{Conversation: "c1", Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
		if _, ok := connection.IsTryNext(err); !ok {
			t.Fatalf("err = %v, want TryNextError", err)
		}
		if server.lastServed.closedCount() != 1 {
			t.Fatalf("served closedCount = %d, want 1", server.lastServed.closedCount())
		}
	})

	t.Run("SetModel error breaks session", func(t *testing.T) {
		r, err := New(Dependencies{
			Sessions: &stubLauncher{fn: func(context.Context, string, []string) (ports.Process, error) {
				p := newStubACPProcess()
				p.setModelErr = true
				return p, nil
			}},
			LookPath:   okLookPath,
			ToolServer: &stubToolServer{}, Arguments: toolarguments.Codec{},
			Clock:    newFakeClock(),
			Settings: stubSettings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		call := baseCall
		call.Options = map[string]string{llm.OptionModel: "m2"}
		_, err = r.RunTask(t.Context(), call, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
		if err == nil {
			t.Fatal("expected SetModel error")
		}
	})

	t.Run("SetReasoning error breaks session", func(t *testing.T) {
		r, err := New(Dependencies{
			Sessions: &stubLauncher{fn: func(context.Context, string, []string) (ports.Process, error) {
				p := newStubACPProcess()
				p.setReasonErr = true
				return p, nil
			}},
			LookPath:   okLookPath,
			ToolServer: &stubToolServer{}, Arguments: toolarguments.Codec{},
			Clock:    newFakeClock(),
			Settings: stubSettings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		call := baseCall
		call.Options = map[string]string{llm.OptionReasoning: "high"}
		_, err = r.RunTask(t.Context(), call, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
		if err == nil {
			t.Fatal("expected SetReasoning error")
		}
	})

	t.Run("Prompt error returns StopError", func(t *testing.T) {
		r, err := New(Dependencies{
			Sessions: &stubLauncher{fn: func(context.Context, string, []string) (ports.Process, error) {
				p := newStubACPProcess()
				p.promptErr = true
				return p, nil
			}},
			LookPath:   okLookPath,
			ToolServer: &stubToolServer{}, Arguments: toolarguments.Codec{},
			Clock:    newFakeClock(),
			Settings: stubSettings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.RunTask(t.Context(), baseCall, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
		if !connection.IsStop(err) {
			t.Fatalf("prompt err = %v, want StopError", err)
		}
	})

	t.Run("send error unwraps and returns raw send error", func(t *testing.T) {
		wantErr := errors.New("client disconnected")
		r, err := New(Dependencies{
			Sessions: &stubLauncher{fn: func(context.Context, string, []string) (ports.Process, error) {
				return newStubACPProcess(), nil
			}},
			LookPath:   okLookPath,
			ToolServer: &stubToolServer{}, Arguments: toolarguments.Codec{},
			Clock:    newFakeClock(),
			Settings: stubSettings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.RunTask(t.Context(), baseCall, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error {
			return wantErr
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("send err = %v, want %v", err, wantErr)
		}
	})

	t.Run("canceled context during prompt returns ctx.Err()", func(t *testing.T) {
		r, err := New(Dependencies{
			Sessions: &stubLauncher{fn: func(context.Context, string, []string) (ports.Process, error) {
				p := newStubACPProcess()
				p.hangPrompt = true
				return p, nil
			}},
			LookPath:   okLookPath,
			ToolServer: &stubToolServer{}, Arguments: toolarguments.Codec{},
			Clock:    newFakeClock(),
			Settings: stubSettings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		_, err = r.RunTask(ctx, baseCall, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("canceled prompt err = %v, want context.DeadlineExceeded", err)
		}
	})
}
