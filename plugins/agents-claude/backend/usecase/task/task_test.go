package task

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/internal/adapter/toolarguments"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/stream"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/usecase/runs"
)

type stubFinder struct{ path string }

func (f stubFinder) Find(string) string { return f.path }

type stubReasoning struct{ level string }

func (r stubReasoning) GetReasoning(string, string) string { return r.level }

type stubEnv struct{ vars []string }

func (e stubEnv) GetVariables() []string { return e.vars }

type stubToolConfig struct {
	path      string
	servers   []string
	writeErr  error
	removeErr error
	removed   []string
}

func (c *stubToolConfig) Write(string, string) (string, []string, error) {
	return c.path, c.servers, c.writeErr
}

func (c *stubToolConfig) Remove(path string) error {
	c.removed = append(c.removed, path)
	return c.removeErr
}

type stubTempDirs struct {
	dir       string
	createErr error
	removeErr error
	removed   []string
}

func (d *stubTempDirs) Create() (string, error) { return d.dir, d.createErr }

func (d *stubTempDirs) Remove(dir string) error {
	d.removed = append(d.removed, dir)
	return d.removeErr
}

type stubTools struct {
	listed  []*tools.ToolInfo
	listErr error
}

func (s *stubTools) ListTools(context.Context) (tools.ToolList, error) {
	if s.listErr != nil {
		return tools.ToolList{}, s.listErr
	}
	return tools.ToolList{Tools: s.listed}, nil
}

func (s *stubTools) InvokeTool(context.Context, tools.Call) (*tools.CallResponse, error) {
	return &tools.CallResponse{}, nil
}

type stubServed struct {
	url      string
	token    string
	closeErr error
	closed   bool
}

func (s *stubServed) GetURL() string   { return s.url }
func (s *stubServed) GetToken() string { return s.token }
func (s *stubServed) Close(context.Context) error {
	s.closed = true
	return s.closeErr
}

type stubToolServer struct {
	served *stubServed
	err    error
}

func (s *stubToolServer) Serve(context.Context, []*tools.ToolInfo, Invoke) (ServedTools, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.served, nil
}

type stubProcess struct {
	output  io.ReadCloser
	stderr  string
	waitErr error
}

func (p *stubProcess) Output() io.ReadCloser { return p.output }
func (p *stubProcess) Stderr() string        { return p.stderr }
func (p *stubProcess) Wait() error           { return p.waitErr }

type stubLauncher struct {
	proc      ports.Process
	err       error
	lastInput ports.Launch
}

func (l *stubLauncher) Launch(_ context.Context, launch ports.Launch) (ports.Process, error) {
	l.lastInput = launch
	if l.err != nil {
		return nil, l.err
	}
	return l.proc, nil
}

func newValidDeps() Dependencies {
	return Dependencies{
		Settings:    new(settings.Settings),
		Finder:      stubFinder{path: "/usr/bin/claude"},
		Reasoning:   stubReasoning{level: "high"},
		Launcher:    &stubLauncher{proc: &stubProcess{output: io.NopCloser(strings.NewReader(""))}},
		ToolConfig:  &stubToolConfig{path: "/tmp/mcp.json"},
		Environment: stubEnv{vars: []string{"PATH=/usr/bin", "CLAUDECODE=1"}},
		Tools:       &stubTools{},
		Arguments:   toolarguments.Codec{}, ToolServer: &stubToolServer{served: &stubServed{url: "http://127.0.0.1:9999", token: "tok"}},
		Runs: runs.New(&stubTempDirs{dir: "/tmp/run-dir"}),
	}
}

func TestTurnFramesAndDescriptions(t *testing.T) {
	if previewChunk != 200 {
		t.Fatalf("previewChunk = %d, want 200", previewChunk)
	}

	readTool := &tools.ToolInfo{Name: "note_read", Title: "Read note", Effect: tools.ReadOnly}
	writeTool := &tools.ToolInfo{Name: "note_write", Title: "", Effect: tools.ReadWrite}
	listed := map[string]*tools.ToolInfo{"note_read": readTool, "note_write": writeTool}

	var frames []*contract.TaskFrame
	tr := newTurn(listed, toolarguments.Codec{}, func(f *contract.TaskFrame) error {
		frames = append(frames, f)
		return nil
	})

	// Text -> Thought -> Text -> Message -> Text increments message IDs properly.
	if err := tr.SendText("hello "); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendText("world"); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendThought("thinking"); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendText("after thought"); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendMessage("standalone"); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendText("next"); err != nil {
		t.Fatal(err)
	}

	if len(frames) != 6 {
		t.Fatalf("frames = %d, want 6", len(frames))
	}
	if frames[0].GetAgentMessageChunk().GetMessageId() != "m1" ||
		frames[1].GetAgentMessageChunk().GetMessageId() != "m1" ||
		frames[2].GetAgentThoughtChunk().GetMessageId() != "t2" ||
		frames[3].GetAgentMessageChunk().GetMessageId() != "m2" ||
		frames[4].GetAgentMessageChunk().GetMessageId() != "m3" ||
		frames[5].GetAgentMessageChunk().GetMessageId() != "m4" {
		t.Errorf("unexpected message ids: %v", frames)
	}

	// SendToolCall pending -> SendToolInput preview -> SendToolCall update -> SendToolResult completed -> duplicate ignored.
	frames = nil
	if err := tr.SendToolCall("c1", "note_write", ""); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 || frames[0].GetToolCall().GetStatus() != contract.ToolCallStatus_TOOL_CALL_STATUS_PENDING ||
		frames[0].GetToolCall().GetTitle() != "note_write" || frames[0].GetToolCall().GetKind() != contract.ToolKind_TOOL_KIND_EDIT {
		t.Fatalf("pending tool call = %+v", frames)
	}

	// Unknown id, too short, missing path/text -> no preview frame.
	if err := tr.SendToolInput("unknown", "note_write", strings.Repeat("a", 250)); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolInput("c1", "note_write", `{"path":"a.md","text":"short"}`); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolInput("c1", "note_write", `{"text":"`+strings.Repeat("x", 220)+`"}`); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolInput("c1", "note_write", `{"path":"a.md","other":"`+strings.Repeat("x", 220)+`"}`); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 {
		t.Fatalf("expected no preview frames yet, got %d", len(frames))
	}

	// Exactly 200 bytes with path and text emits diff preview.
	prefix := `{"path":"a.md","text":"`
	longText := strings.Repeat("z", 200-len(prefix))
	if err := tr.SendToolInput("c1", "note_write", prefix+longText); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 2 || len(frames[1].GetToolCallUpdate().GetDiffs()) != 1 || frames[1].GetToolCallUpdate().GetDiffs()[0].GetPath() != "a.md" {
		t.Fatalf("expected diff preview frame, got %+v", frames)
	}

	// Update for existing call, then finish, then further calls/inputs/results are ignored.
	if err := tr.SendToolCall("c1", "note_write", `{"path":"a.md","text":"done"}`); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolResult("c1", false); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolResult("c1", true); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolCall("c1", "note_write", `{"path":"a.md"}`); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolInput("c1", "note_write", prefix+strings.Repeat("z", 500)); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolResult("unknown", true); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 4 || frames[3].GetToolCallUpdate().GetStatus() != contract.ToolCallStatus_TOOL_CALL_STATUS_COMPLETED {
		t.Fatalf("after finish frames = %d %+v", len(frames), frames)
	}

	// Failed tool result and read-only tool input ignored.
	frames = nil
	if err := tr.SendToolCall("c2", "note_read", `{"path":"b.md"}`); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolInput("c2", "note_read", prefix+strings.Repeat("z", 300)); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolResult("c2", true); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 2 || frames[0].GetToolCall().GetKind() != contract.ToolKind_TOOL_KIND_READ ||
		frames[0].GetToolCall().GetTitle() != "Read note" ||
		frames[1].GetToolCallUpdate().GetStatus() != contract.ToolCallStatus_TOOL_CALL_STATUS_FAILED {
		t.Fatalf("read tool frames = %+v", frames)
	}

	// Unlisted tool and argument descriptions.
	title, kind := describeTool(nil, "WebSearch")
	if title != "WebSearch" || kind != contract.ToolKind_TOOL_KIND_OTHER {
		t.Errorf("describeTool(nil) = (%q, %v)", title, kind)
	}
	content, locs := describeArguments(toolarguments.Codec{}, readTool, "")
	if content != nil || locs != nil {
		t.Errorf("describeArguments(empty) = (%v, %v)", content, locs)
	}
	content, locs = describeArguments(toolarguments.Codec{}, nil, `{"path":"x.md"}`)
	if locs != nil || len(content) != 1 {
		t.Errorf("describeArguments(unlisted) = (%v, %v)", content, locs)
	}
	content, locs = describeArguments(toolarguments.Codec{}, readTool, `{"path":"x.md"}`)
	if len(locs) != 1 || locs[0].GetPath() != "x.md" || locs[0].GetLine() != 0 || len(content) != 1 {
		t.Errorf("describeArguments(listed) = (%v, %v)", content, locs)
	}
	content, locs = describeArguments(toolarguments.Codec{}, readTool, `{}`)
	if content != nil || locs != nil {
		t.Errorf("describeArguments(empty obj) = (%v, %v)", content, locs)
	}

	// SendMessage error propagation records sendErr.
	boom := errors.New("send failed")
	errTurn := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return boom })
	if err := errTurn.SendMessage("oops"); !errors.Is(err, boom) || !errors.Is(errTurn.sendErr, boom) {
		t.Errorf("SendMessage err = %v, sendErr = %v", err, errTurn.sendErr)
	}
}

func TestSessionsLRUAndEviction(t *testing.T) {
	if maxSessions != 64 {
		t.Fatalf("maxSessions = %d, want 64", maxSessions)
	}
	var s sessions
	if got := s.get(""); got != "" {
		t.Errorf("get empty = %q", got)
	}
	s.set("", "s0")
	s.set("k0", "")
	if got := s.get("k0"); got != "" || len(s.order) != 0 {
		t.Errorf("empty key/session should not store: got=%q order=%d", got, len(s.order))
	}

	for i := range maxSessions {
		s.set("k"+strconv.Itoa(i), "s"+strconv.Itoa(i))
	}
	if s.get("k0") != "s0" {
		t.Fatalf("k0 evicted early")
	}
	// Touch k0 so k1 becomes the oldest.
	s.set("k0", "s0-updated")
	s.set("k64", "s64")

	if s.get("k0") != "s0-updated" {
		t.Errorf("k0 = %q, want s0-updated", s.get("k0"))
	}
	if s.get("k1") != "" {
		t.Errorf("k1 should be evicted, got %q", s.get("k1"))
	}
	if s.get("k64") != "s64" {
		t.Errorf("k64 = %q, want s64", s.get("k64"))
	}
}

func TestFailureMessageExtraction(t *testing.T) {
	fallback := errors.New("exit status 1")
	if got := getFailureMessage(fallback, "   \n "); got != "exit status 1" {
		t.Errorf("empty output = %q", got)
	}
	if got := getFailureMessage(fallback, "noise\nError: token expired\ntrailing"); got != "token expired" {
		t.Errorf("error prefix = %q", got)
	}
	if got := getFailureMessage(fallback, "error:"); got != "error:" {
		t.Errorf("exact error: = %q, want error:", got)
	}
	if got := getFailureMessage(fallback, "first\n  final line  "); got != "final line" {
		t.Errorf("last line = %q, want final line", got)
	}
}

func TestRunnerNewDependenciesAndDetectConnections(t *testing.T) {
	if listLimit != 10*time.Second {
		t.Fatalf("listLimit = %v, want 10s", listLimit)
	}
	for i := range 9 {
		deps := newValidDeps()
		switch i {
		case 0:
			deps.Settings = nil
		case 1:
			deps.Finder = nil
		case 2:
			deps.Reasoning = nil
		case 3:
			deps.Launcher = nil
		case 4:
			deps.ToolConfig = nil
		case 5:
			deps.Environment = nil
		case 6:
			deps.ToolServer = nil
		case 7:
			deps.Runs = nil
		case 8:
			deps.Arguments = nil
		}
		if _, err := New(deps); err == nil {
			t.Errorf("case %d: expected error for missing dependency", i)
		}
	}

	deps := newValidDeps()
	deps.Finder = stubFinder{path: ""}
	r, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	detected, err := r.DetectConnections(t.Context(), connection.Call{})
	if err != nil || detected == nil || len(detected) != 0 {
		t.Errorf("DetectConnections(missing) = (%#v, %v), want non-nil empty slice", detected, err)
	}
	if env := r.GetEnvironment(); !slices.Contains(env, "PATH=/usr/bin") || slices.Contains(env, "CLAUDECODE=1") {
		t.Errorf("GetEnvironment = %v", env)
	}
}

func TestRunnerRunTaskAndEndTurn(t *testing.T) {
	t.Run("missing_program_is_try_next", func(t *testing.T) {
		deps := newValidDeps()
		deps.Finder = stubFinder{path: ""}
		r, err := New(deps)
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
		wait, isTryNext := connection.IsTryNext(err)
		if !isTryNext || wait != 0 {
			t.Errorf("err = %v, want try-next wait 0", err)
		}
	})

	t.Run("list_tools_and_serve_tools_errors", func(t *testing.T) {
		deps := newValidDeps()
		deps.Tools = &stubTools{listErr: errors.New("list failed")}
		r, err := New(deps)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); !connection.IsStop(err) {
			t.Errorf("list error = %v, want stop", err)
		}

		deps2 := newValidDeps()
		deps2.Tools = &stubTools{listed: []*tools.ToolInfo{{Name: "note_read"}}}
		deps2.ToolServer = &stubToolServer{err: errors.New("serve failed")}
		r2, err := New(deps2)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r2.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); !connection.IsStop(err) {
			t.Errorf("serve error = %v, want stop", err)
		}
	})

	t.Run("launch_error_and_send_error", func(t *testing.T) {
		deps := newValidDeps()
		deps.Launcher = &stubLauncher{err: errors.New("exec failed")}
		r, err := New(deps)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); err == nil {
			t.Error("expected launch error")
		}

		boom := errors.New("client gone")
		deps2 := newValidDeps()
		line := `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"hi"}}}` + "\n"
		deps2.Launcher = &stubLauncher{proc: &stubProcess{output: io.NopCloser(strings.NewReader(line))}}
		r2, err := New(deps2)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r2.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return boom }); !errors.Is(err, boom) {
			t.Errorf("sendErr = %v, want boom", err)
		}
	})

	t.Run("happy_path_and_end_turn_variants", func(t *testing.T) {
		deps := newValidDeps()
		launcher := &stubLauncher{
			proc: &stubProcess{output: io.NopCloser(strings.NewReader(`{"type":"result","subtype":"success","session_id":"sess-1"}` + "\n"))},
		}
		deps.Launcher = launcher
		r, err := New(deps)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if closeErr := r.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		})

		done, err := r.RunTask(t.Context(), connection.Call{ConnectionID: "c1"}, &contract.TaskRequest{Conversation: "conv-1", Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })
		if err != nil || done.GetStopReason() != contract.StopReason_STOP_REASON_END_TURN {
			t.Fatalf("RunTask = (%v, %v)", done, err)
		}
		idx := slices.Index(launcher.lastInput.Args, "--max-turns")
		if idx < 0 || idx+1 >= len(launcher.lastInput.Args) || launcher.lastInput.Args[idx+1] != "1" {
			t.Errorf("expected --max-turns 1 in args: %v", launcher.lastInput.Args)
		}

		// endTurn variants.
		tr := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return nil })
		if d, err := endTurn(tr, stream.ReasonMaxTurns); err != nil || d.GetStopReason() != contract.StopReason_STOP_REASON_MAX_TURN_REQUESTS {
			t.Errorf("endTurn(maxTurns) = (%v, %v)", d, err)
		}
		if _, err := endTurn(tr, "rate limited"); !connection.IsStop(err) {
			t.Errorf("endTurn(reason) = %v, want stop", err)
		}
		boom := errors.New("send err")
		errTr := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return boom })
		if _, err := endTurn(errTr, "rate limited"); !errors.Is(err, boom) {
			t.Errorf("endTurn(send err) = %v, want boom", err)
		}
	})
}
