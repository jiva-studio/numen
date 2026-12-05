package acpclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/ports"
)

type stubProcess struct {
	mu       sync.Mutex
	dir      string
	stderr   string
	sent     [][]byte
	sendErr  error
	sendFn   func(line []byte) error
	recvFn   func() ([]byte, error)
	closeErr error
	closeCnt int
}

func (p *stubProcess) Dir() string {
	return p.dir
}

func (p *stubProcess) Send(line []byte) error {
	cp := append([]byte(nil), line...)
	p.mu.Lock()
	p.sent = append(p.sent, cp)
	fn := p.sendFn
	err := p.sendErr
	p.mu.Unlock()
	if fn != nil {
		return fn(cp)
	}
	return err
}

func (p *stubProcess) Receive() ([]byte, error) {
	if p.recvFn != nil {
		return p.recvFn()
	}
	return nil, io.EOF
}

func (p *stubProcess) Stderr() string {
	return p.stderr
}

func (p *stubProcess) Close() error {
	p.mu.Lock()
	p.closeCnt++
	err := p.closeErr
	p.mu.Unlock()
	return err
}

func (p *stubProcess) sentCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.sent)
}

func (p *stubProcess) sentAt(i int) []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sent[i]
}

func (p *stubProcess) closeCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closeCnt
}

type stubLauncher struct {
	launchFn func(ctx context.Context, program string, command []string) (ports.Process, error)
}

func (l *stubLauncher) Launch(ctx context.Context, program string, command []string) (ports.Process, error) {
	return l.launchFn(ctx, program, command)
}

type stubHandler struct {
	updates   []acp.Update
	updateErr error
	allowed   map[string]bool
}

func (h *stubHandler) HandleUpdate(u acp.Update) error {
	h.updates = append(h.updates, u)
	return h.updateErr
}

func (h *stubHandler) IsAllowed(tool string) bool {
	return h.allowed[tool]
}

func makeLineQueue(lines ...string) func() ([]byte, error) {
	idx := 0
	return func() ([]byte, error) {
		if idx >= len(lines) {
			return nil, io.EOF
		}
		line := lines[idx]
		idx++
		return []byte(line), nil
	}
}

func TestProtocolConstantsAndProgramName(t *testing.T) {
	if protocolVersion != 1 {
		t.Fatalf("protocolVersion = %d, want 1", protocolVersion)
	}
	if methodNotFound != -32601 {
		t.Fatalf("methodNotFound = %d, want -32601", methodNotFound)
	}
	if permissionRefused != -32000 {
		t.Fatalf("permissionRefused = %d, want -32000", permissionRefused)
	}
	if cancelGrace != 2*time.Second {
		t.Fatalf("cancelGrace = %v, want 2s", cancelGrace)
	}
	if closeLimit != 5*time.Second {
		t.Fatalf("closeLimit = %v, want 5s", closeLimit)
	}
	if got := getProgramName("/usr/local/bin/helper.exe"); got != "helper" {
		t.Fatalf("getProgramName = %q, want helper", got)
	}
}

func TestSessionOpen(t *testing.T) {
	errClose := errors.New("close failed")

	t.Run("empty command returns error without launching", func(t *testing.T) {
		launched := false
		launcher := &stubLauncher{
			launchFn: func(_ context.Context, _ string, _ []string) (ports.Process, error) {
				launched = true
				return &stubProcess{}, nil
			},
		}
		if _, err := openSession(t.Context(), launcher, new(clocktest.Fake), acp.Start{}); err == nil {
			t.Fatal("expected error for empty command")
		}
		if launched {
			t.Fatal("launcher must not be called for empty command")
		}
	})

	t.Run("initialize error stops process and joins close error", func(t *testing.T) {
		proc := &stubProcess{
			recvFn:   makeLineQueue(`{"jsonrpc":"2.0","id":1,"error":{"code":-1,"message":"init failed"}}`),
			closeErr: errClose,
		}
		launcher := &stubLauncher{
			launchFn: func(_ context.Context, _ string, _ []string) (ports.Process, error) { return proc, nil },
		}
		_, err := openSession(t.Context(), launcher, new(clocktest.Fake), acp.Start{Command: []string{"/bin/agent.bin"}})
		if err == nil || !errors.Is(err, errClose) || !strings.Contains(err.Error(), "init failed") {
			t.Fatalf("got error %v, want init failed joined with errClose", err)
		}
		if proc.closeCount() != 1 {
			t.Fatalf("closeCount = %d, want 1", proc.closeCount())
		}
	})

	t.Run("servers without http capability returns wrapped error and stops process", func(t *testing.T) {
		proc := &stubProcess{
			recvFn: makeLineQueue(`{"jsonrpc":"2.0","id":1,"result":{"agentCapabilities":{"mcpCapabilities":{"http":false}}}}`),
		}
		launcher := &stubLauncher{
			launchFn: func(_ context.Context, _ string, _ []string) (ports.Process, error) { return proc, nil },
		}
		_, err := openSession(t.Context(), launcher, new(clocktest.Fake), acp.Start{
			Command: []string{"/bin/agent"},
			Servers: []acp.Server{{Name: acp.ServerName, URL: "http://127.0.0.1:9999", Token: "tok"}},
		})
		if !errors.Is(err, errNoHTTPServers) {
			t.Fatalf("got error %v, want wrapped %v", err, errNoHTTPServers)
		}
		if proc.closeCount() != 1 {
			t.Fatalf("closeCount = %d, want 1", proc.closeCount())
		}
	})

	t.Run("session create error stops process and joins close error", func(t *testing.T) {
		proc := &stubProcess{
			recvFn: makeLineQueue(
				`{"jsonrpc":"2.0","id":1,"result":{"agentCapabilities":{}}}`,
				`{"jsonrpc":"2.0","id":2,"error":{"code":-1,"message":"create failed"}}`,
			),
			closeErr: errClose,
		}
		launcher := &stubLauncher{
			launchFn: func(_ context.Context, _ string, _ []string) (ports.Process, error) { return proc, nil },
		}
		_, err := openSession(t.Context(), launcher, new(clocktest.Fake), acp.Start{Command: []string{"/bin/agent"}})
		if err == nil || !errors.Is(err, errClose) || !strings.Contains(err.Error(), "create failed") {
			t.Fatalf("got error %v, want create failed joined with errClose", err)
		}
		if proc.closeCount() != 1 {
			t.Fatalf("closeCount = %d, want 1", proc.closeCount())
		}
	})

	t.Run("successful open sends protocol version 1 and jsonrpc 2.0", func(t *testing.T) {
		proc := &stubProcess{
			dir: "/tmp/work",
			recvFn: makeLineQueue(
				`{"jsonrpc":"2.0","id":1,"result":{"agentCapabilities":{"sessionCapabilities":{"close":{}}}}}`,
				`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"s1","models":{"currentModelId":"m1","availableModels":[{"modelId":"m1","name":"One"},{"modelId":"m2","name":"Two"}]}}}`,
			),
		}
		launcher := &stubLauncher{
			launchFn: func(_ context.Context, _ string, _ []string) (ports.Process, error) { return proc, nil },
		}
		sess, err := openSession(t.Context(), launcher, new(clocktest.Fake), acp.Start{Command: []string{"/bin/agent.sh"}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sess.program != "agent" || !sess.canClose {
			t.Fatalf("program=%q canClose=%v, want agent, true", sess.program, sess.canClose)
		}
		var initMsg struct {
			JSONRPC string `json:"jsonrpc"`
			Params  struct {
				ProtocolVersion int `json:"protocolVersion"`
			} `json:"params"`
		}
		if err := json.Unmarshal(proc.sentAt(0), &initMsg); err != nil {
			t.Fatalf("unmarshal init message: %v", err)
		}
		if initMsg.JSONRPC != "2.0" || initMsg.Params.ProtocolVersion != 1 {
			t.Fatalf("init message = %+v, want jsonrpc 2.0 and protocolVersion 1", initMsg)
		}
	})
}

func TestSetModelAndSetReasoning(t *testing.T) {
	t.Run("model selection validation, error, and update", func(t *testing.T) {
		proc := &stubProcess{
			recvFn: makeLineQueue(
				`{"jsonrpc":"2.0","id":1,"error":{"code":-1,"message":"denied"}}`,
				`{"jsonrpc":"2.0","id":2,"result":{}}`,
			),
		}
		sess := &Session{
			wire: &wire{transport: proc}, lifecycle: proc,
			program: "agent",
			id:      "s1",
			choice: choice{models: []acp.Model{{ID: "m1", Name: "One"}, {ID: "m2", Name: "Two"}}, current: "m1"},
			names:   map[string]string{},
		}

		if err := sess.SetModel(t.Context(), ""); err != nil {
			t.Fatalf("empty model error: %v", err)
		}
		if err := sess.SetModel(t.Context(), "m1"); err != nil {
			t.Fatalf("current model error: %v", err)
		}
		if proc.sentCount() != 0 {
			t.Fatalf("sentCount = %d, want 0 for no-op model calls", proc.sentCount())
		}

		if err := sess.SetModel(t.Context(), "m3"); err == nil || !strings.Contains(err.Error(), "offers no model") {
			t.Fatalf("got error %v, want unknown model error", err)
		}

		if err := sess.SetModel(t.Context(), "m2"); err == nil || !strings.Contains(err.Error(), "denied") {
			t.Fatalf("got error %v, want denied", err)
		}
		if sess.GetListing().Current != "m1" {
			t.Fatalf("Current = %q after failed SetModel, want m1", sess.GetListing().Current)
		}

		if err := sess.SetModel(t.Context(), "m2"); err != nil {
			t.Fatalf("SetModel(m2) error: %v", err)
		}
		if sess.GetListing().Current != "m2" {
			t.Fatalf("Current = %q, want m2", sess.GetListing().Current)
		}
		if err := sess.SetModel(t.Context(), "m2"); err != nil {
			t.Fatalf("repeat SetModel(m2) error: %v", err)
		}
		if proc.sentCount() != 2 {
			t.Fatalf("sentCount = %d, want 2", proc.sentCount())
		}
	})

	t.Run("no models returns errNoModelChoice", func(t *testing.T) {
		sess := &Session{wire: &wire{transport: &stubProcess{}}, lifecycle: &stubProcess{}, program: "agent", id: "s1", names: map[string]string{}}
		err := sess.SetModel(t.Context(), "m1")
		if !errors.Is(err, errNoModelChoice) {
			t.Fatalf("got error %v, want wrapped %v", err, errNoModelChoice)
		}
	})

	t.Run("reasoning selection no-ops, error, and update", func(t *testing.T) {
		proc := &stubProcess{
			recvFn: makeLineQueue(
				`{"jsonrpc":"2.0","id":1,"error":{"code":-1,"message":"bad level"}}`,
				`{"jsonrpc":"2.0","id":2,"result":{}}`,
			),
		}
		sess := &Session{
			wire: &wire{transport: proc}, lifecycle: proc,
			program:        "agent",
			id:             "s1",
			choice: choice{
				thoughtOption: "thinking", thoughtCurrent: "medium",
				thoughtLevels: []acp.Level{{Name: "medium", Title: "Medium"}, {Name: "high", Title: "High"}},
			},
			names:          map[string]string{},
		}

		if err := sess.SetReasoning(t.Context(), ""); err != nil {
			t.Fatalf("empty level error: %v", err)
		}
		if err := sess.SetReasoning(t.Context(), "medium"); err != nil {
			t.Fatalf("current level error: %v", err)
		}
		if err := sess.SetReasoning(t.Context(), "unknown"); err != nil {
			t.Fatalf("unknown level error: %v", err)
		}
		if proc.sentCount() != 0 {
			t.Fatalf("sentCount = %d, want 0 for no-op reasoning calls", proc.sentCount())
		}

		if err := sess.SetReasoning(t.Context(), "high"); err == nil || !strings.Contains(err.Error(), "bad level") {
			t.Fatalf("got error %v, want bad level", err)
		}
		if sess.GetListing().Level != "medium" {
			t.Fatalf("Level = %q after failed SetReasoning, want medium", sess.GetListing().Level)
		}

		if err := sess.SetReasoning(t.Context(), "high"); err != nil {
			t.Fatalf("SetReasoning(high) error: %v", err)
		}
		if sess.GetListing().Level != "high" {
			t.Fatalf("Level = %q, want high", sess.GetListing().Level)
		}
		if err := sess.SetReasoning(t.Context(), "high"); err != nil {
			t.Fatalf("repeat SetReasoning(high) error: %v", err)
		}
		if proc.sentCount() != 2 {
			t.Fatalf("sentCount = %d, want 2", proc.sentCount())
		}
	})
}

func TestPromptCloseAndStop(t *testing.T) {
	errClose := errors.New("proc close error")

	t.Run("prompt returns error on invalid result JSON", func(t *testing.T) {
		proc := &stubProcess{
			recvFn: makeLineQueue(`{"jsonrpc":"2.0","id":1,"result":"not-an-object"}`),
		}
		sess := &Session{wire: &wire{transport: proc}, lifecycle: proc, program: "agent", id: "s1", names: map[string]string{}}
		_, err := sess.Prompt(t.Context(), []string{"hello"}, nil)
		if err == nil || !strings.Contains(err.Error(), "read the end of the turn") {
			t.Fatalf("got error %v, want decode error", err)
		}
	})

	t.Run("close skips session/close when id is empty", func(t *testing.T) {
		proc := &stubProcess{}
		sess := &Session{wire: &wire{transport: proc}, lifecycle: proc, program: "agent", canClose: true, id: "", names: map[string]string{}}
		if err := sess.Close(t.Context()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if proc.sentCount() != 0 || proc.closeCount() != 1 {
			t.Fatalf("sentCount=%d closeCount=%d, want 0, 1", proc.sentCount(), proc.closeCount())
		}
	})

	t.Run("stop marks stopped and returns proc close error on repeat calls", func(t *testing.T) {
		proc := &stubProcess{closeErr: errClose}
		sess := &Session{wire: &wire{transport: proc}, lifecycle: proc, program: "agent", canClose: true, id: "s1", names: map[string]string{}}

		if err := sess.Stop(); !errors.Is(err, errClose) {
			t.Fatalf("first Stop = %v, want %v", err, errClose)
		}
		if err := sess.Stop(); !errors.Is(err, errClose) {
			t.Fatalf("second Stop = %v, want %v", err, errClose)
		}
		if err := sess.Close(t.Context()); !errors.Is(err, errClose) {
			t.Fatalf("Close after Stop = %v, want %v", err, errClose)
		}
		if proc.sentCount() != 0 {
			t.Fatalf("sentCount = %d, want 0 after Stop", proc.sentCount())
		}
		if proc.closeCount() != 1 {
			t.Fatalf("closeCount = %d, want 1", proc.closeCount())
		}
	})
}

func TestRPCCallErrorsRequestsAndCancellation(t *testing.T) {
	errSend := errors.New("broken pipe")
	errRecv := errors.New("read reset")

	t.Run("send error is wrapped", func(t *testing.T) {
		proc := &stubProcess{sendErr: errSend}
		sess := &Session{wire: &wire{transport: proc}, lifecycle: proc, program: "agent", id: "s1", names: map[string]string{}}
		_, err := sess.call(t.Context(), methodPrompt, map[string]any{}, nil)
		if !errors.Is(err, errSend) {
			t.Fatalf("got error %v, want wrapped %v", err, errSend)
		}
	})

	t.Run("receive error is returned via getReadError", func(t *testing.T) {
		proc := &stubProcess{
			recvFn: func() ([]byte, error) { return nil, errRecv },
		}
		sess := &Session{wire: &wire{transport: proc}, lifecycle: proc, program: "agent", id: "s1", names: map[string]string{}}
		_, err := sess.call(t.Context(), methodPrompt, map[string]any{}, nil)
		if !errors.Is(err, errRecv) {
			t.Fatalf("got error %v, want wrapped %v", err, errRecv)
		}
	})

	t.Run("send marshaling error returns error without sending", func(t *testing.T) {
		proc := &stubProcess{}
		sess := &Session{wire: &wire{transport: proc}, lifecycle: proc, program: "agent", id: "s1", names: map[string]string{}}
		if err := sess.send(rpcRequest{Params: make(chan int)}); err == nil {
			t.Fatal("expected marshal error")
		}
		if proc.sentCount() != 0 {
			t.Fatalf("sentCount = %d, want 0", proc.sentCount())
		}
	})

	t.Run("incoming requests with single-digit id and permission rejection", func(t *testing.T) {
		proc := &stubProcess{
			recvFn: makeLineQueue(
				`not valid json`,
				`{"jsonrpc":"2.0","id":7,"method":"unknown/op"}`,
				`{"jsonrpc":"2.0","id":8,"method":"session/request_permission","params":{"sessionId":"s1","toolCall":{"toolCallId":"t1"},"options":[]}}`,
				`{"jsonrpc":"2.0","id":1,"result":{"stopReason":"end_turn"}}`,
			),
		}
		sess := &Session{wire: &wire{transport: proc}, lifecycle: proc, program: "agent", id: "s1", names: map[string]string{}}
		reason, err := sess.Prompt(t.Context(), []string{"hi"}, &stubHandler{})
		if err != nil || reason != acp.StopEndTurn {
			t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, err, acp.StopEndTurn)
		}
		if proc.sentCount() != 3 {
			t.Fatalf("sentCount = %d, want 3 (prompt + 2 replies)", proc.sentCount())
		}
		var unknownReply rpcRequest
		if err := json.Unmarshal(proc.sentAt(1), &unknownReply); err != nil {
			t.Fatalf("unmarshal unknown reply: %v", err)
		}
		if unknownReply.Error == nil || unknownReply.Error.Code != methodNotFound {
			t.Fatalf("unknown reply error = %+v, want code %d", unknownReply.Error, methodNotFound)
		}
		var permReply rpcRequest
		if err := json.Unmarshal(proc.sentAt(2), &permReply); err != nil {
			t.Fatalf("unmarshal perm reply: %v", err)
		}
		if permReply.Error == nil || permReply.Error.Code != permissionRefused {
			t.Fatalf("perm reply error = %+v, want code %d", permReply.Error, permissionRefused)
		}
	})

	t.Run("answerRequest send failure wraps error", func(t *testing.T) {
		proc := &stubProcess{sendErr: errSend}
		sess := &Session{wire: &wire{transport: proc}, lifecycle: proc, program: "agent", id: "s1", names: map[string]string{}}
		err := sess.answerRequest(rpcMessage{ID: json.RawMessage("1"), Method: "unknown/op"}, nil)
		if !errors.Is(err, errSend) {
			t.Fatalf("got error %v, want wrapped %v", err, errSend)
		}
	})

	t.Run("handleMessage ignores non-empty method without id", func(t *testing.T) {
		sess := &Session{wire: &wire{transport: &stubProcess{}}, lifecycle: &stubProcess{}, program: "agent", id: "s1", names: map[string]string{}}
		isFinal, result, err := sess.handleMessage(rpcMessage{Method: "other/event"}, "", "m", nil)
		if isFinal || result != nil || err != nil {
			t.Fatalf("handleMessage = (%v, %s, %v), want (false, nil, nil)", isFinal, result, err)
		}
	})

	t.Run("prompt cancellation sends session/cancel without halting when turn ends", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancelSent := make(chan struct{})
		proc := &stubProcess{}
		proc.sendFn = func(line []byte) error {
			if strings.Contains(string(line), methodCancel) {
				close(cancelSent)
			}
			return nil
		}
		proc.recvFn = func() ([]byte, error) {
			cancel()
			<-cancelSent
			return []byte(`{"jsonrpc":"2.0","id":1,"result":{"stopReason":"canceled"}}`), nil
		}
		sess := &Session{wire: &wire{transport: proc}, lifecycle: proc, timer: new(clocktest.Fake), program: "agent", id: "s1", names: map[string]string{}}
		reason, err := sess.Prompt(ctx, []string{"hi"}, nil)
		if err != nil || !reason.IsCanceled() {
			t.Fatalf("Prompt = (%q, %v), want canceled reason", reason, err)
		}
		if proc.closeCount() != 0 {
			t.Fatalf("closeCount = %d, want 0 when turn ends gracefully", proc.closeCount())
		}
	})

	t.Run("prompt cancellation halts the program when the grace passes before the turn ends", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		timer := &startedTimer{Fake: new(clocktest.Fake), started: make(chan struct{})}
		cancelSent := make(chan struct{})
		halted := make(chan struct{})
		proc := &stubProcess{}
		proc.sendFn = func(line []byte) error {
			if strings.Contains(string(line), methodCancel) {
				close(cancelSent)
			}
			return nil
		}
		proc.recvFn = func() ([]byte, error) {
			cancel()
			<-cancelSent
			<-timer.started
			timer.Advance(cancelGrace - time.Nanosecond)
			if proc.closeCount() != 0 {
				t.Errorf("closeCount = %d before the grace passed, want 0", proc.closeCount())
			}
			timer.Advance(time.Nanosecond)
			<-halted
			return nil, io.EOF
		}
		wrapProc := &hookCloseProcess{stubProcess: proc, onClose: func() { close(halted) }}
		sess := &Session{wire: &wire{transport: wrapProc}, lifecycle: wrapProc, timer: timer, program: "agent", id: "s1", names: map[string]string{}}

		_, err := sess.Prompt(ctx, []string{"hi"}, nil)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got error %v, want context.Canceled", err)
		}
		if proc.closeCount() != 1 {
			t.Fatalf("closeCount = %d, want 1 once the grace passed", proc.closeCount())
		}
	})

	t.Run("prompt cancellation halts immediately when cancel send fails", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		halted := make(chan struct{})
		proc := &stubProcess{}
		proc.sendFn = func(line []byte) error {
			if strings.Contains(string(line), methodCancel) {
				return errSend
			}
			return nil
		}
		proc.recvFn = func() ([]byte, error) {
			cancel()
			<-halted
			return nil, io.EOF
		}
		wrapProc := &hookCloseProcess{stubProcess: proc, onClose: func() { close(halted) }}
		sess := &Session{wire: &wire{transport: wrapProc}, lifecycle: wrapProc, program: "agent", id: "s1", names: map[string]string{}}

		_, err := sess.Prompt(ctx, []string{"hi"}, nil)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got error %v, want context.Canceled", err)
		}
		if proc.closeCount() != 1 {
			t.Fatalf("closeCount = %d, want 1", proc.closeCount())
		}
	})

	t.Run("non-prompt cancellation halts without sending session/cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		halted := make(chan struct{})
		proc := &stubProcess{}
		proc.recvFn = func() ([]byte, error) {
			cancel()
			<-halted
			return nil, io.EOF
		}
		wrapProc := &hookCloseProcess{stubProcess: proc, onClose: func() { close(halted) }}
		sess := &Session{wire: &wire{transport: wrapProc}, lifecycle: wrapProc, program: "agent", id: "s1", names: map[string]string{}}

		_, err := sess.call(ctx, "initialize", map[string]any{}, nil)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got error %v, want context.Canceled", err)
		}
		if proc.sentCount() != 1 {
			t.Fatalf("sentCount = %d, want 1 (no session/cancel)", proc.sentCount())
		}
		if proc.closeCount() != 1 {
			t.Fatalf("closeCount = %d, want 1", proc.closeCount())
		}
	})
}

type hookCloseProcess struct {
	*stubProcess
	onClose func()
}

func (h *hookCloseProcess) Close() error {
	err := h.stubProcess.Close()
	if h.onClose != nil {
		h.onClose()
	}
	return err
}

func TestReadErrorAndFailureMessage(t *testing.T) {
	t.Run("getReadError prefers context error over EOF", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		sess := &Session{wire: &wire{transport: &stubProcess{stderr: "error: ignored"}}, lifecycle: &stubProcess{stderr: "error: ignored"}, program: "agent"}
		if err := sess.getReadError(ctx, methodPrompt, io.EOF); !errors.Is(err, context.Canceled) {
			t.Fatalf("got error %v, want context.Canceled", err)
		}
	})

	t.Run("getReadError formats exit error on EOF", func(t *testing.T) {
		sess := &Session{wire: &wire{transport: &stubProcess{stderr: "warn\nERROR: bad config\ntail"}}, lifecycle: &stubProcess{stderr: "warn\nERROR: bad config\ntail"}, program: "agent"}
		err := sess.getReadError(t.Context(), methodPrompt, io.EOF)
		if err == nil || err.Error() != "bad config" {
			t.Fatalf("got error %v, want bad config", err)
		}
	})

	t.Run("writeFailureMessage cases", func(t *testing.T) {
		cause := errors.New("agent exited")
		if got := writeFailureMessage(cause, "   \n  "); got != "agent exited" {
			t.Fatalf("empty stderr = %q, want agent exited", got)
		}
		if got := writeFailureMessage(cause, "line1\n  final line  \n"); got != "final line" {
			t.Fatalf("no error prefix = %q, want final line", got)
		}
		if got := writeFailureMessage(cause, "error:\n  fallback line  "); got != "fallback line" {
			t.Fatalf("bare error prefix = %q, want fallback line", got)
		}
		if got := writeFailureMessage(cause, "info\n  Error:  first cause \nlast"); got != "first cause" {
			t.Fatalf("prefixed line = %q, want first cause", got)
		}
	})
}

func TestConfigOptionsReadModelsAndLevels(t *testing.T) {
	sess := &Session{}
	sess.choice.readConfigOptions([]configOption{
		{
			ID:           "model",
			Category:     "model",
			Type:         "select",
			CurrentValue: "m2",
			Options: []optionValue{
				{Name: "Group", Options: []optionValue{
					{Value: "m1", Name: "Model One"},
					{Value: "m2", Name: "Model Two"},
				}},
			},
		},
		{
			ID:           "thought",
			Category:     "thought_level",
			Type:         "select",
			CurrentValue: "high",
			Options: []optionValue{
				{Value: "low", Name: ""},
				{Value: "high", Name: "High"},
			},
		},
	})
	listing := sess.GetListing()
	if listing.Current != "m2" || len(listing.Models) != 2 || listing.Models[0].ID != "m1" || listing.Models[1].Name != "Model Two" {
		t.Fatalf("models listing = %+v", listing)
	}
	if listing.Level != "high" || len(listing.Levels) != 2 || listing.Levels[0].Title != "low" || listing.Levels[1].Title != "High" {
		t.Fatalf("levels listing = %+v", listing)
	}
}

// startedTimer is a fake timer that tells when a wait on it has begun, so a test moves the time only after.
type startedTimer struct {
	*clocktest.Fake
	started chan struct{}
}

func (s *startedTimer) StartTimer(d time.Duration) <-chan time.Time {
	fired := s.Fake.StartTimer(d)
	close(s.started)
	return fired
}
