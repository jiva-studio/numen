package task

import (
	"context"
	"errors"
	"io"
	"slices"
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

type stubSettings struct{}

func (stubSettings) Get() settings.Values { return settings.Values{} }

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
		Settings:    stubSettings{},
		Finder:      stubFinder{path: "/usr/bin/claude"},
		Reasoning:   stubReasoning{level: "high"},
		Launcher:    &stubLauncher{proc: &stubProcess{output: io.NopCloser(strings.NewReader(""))}},
		ToolConfig:  &stubToolConfig{path: "/tmp/mcp.json"},
		Environment: stubEnv{vars: []string{"PATH=/usr/bin", "CLAUDECODE=1"}},
		Tools:       &stubTools{},
		Arguments:   toolarguments.Codec{}, ToolServer: &stubToolServer{served: &stubServed{url: "http://127.0.0.1:9999", token: "tok"}},
		Runs:     runs.New(&stubTempDirs{dir: "/tmp/run-dir"}),
		Sessions: &memorySessions{byKey: map[string]string{}},
	}
}

func sendAll(t *testing.T, reports ...func(*turn) error) []*contract.TaskFrame {
	t.Helper()
	var frames []*contract.TaskFrame
	tr := newTurn(map[string]*tools.ToolInfo{
		"note_read":  {Name: "note_read", Title: "Read note", Effect: tools.ReadOnly},
		"note_write": {Name: "note_write", Effect: tools.ReadWrite},
	}, toolarguments.Codec{}, func(frame *contract.TaskFrame) error {
		frames = append(frames, frame)
		return nil
	})
	for _, report := range reports {
		if err := report(tr); err != nil {
			t.Fatal(err)
		}
	}
	return frames
}

func reportText(text string) func(*turn) error {
	return func(tr *turn) error { return tr.SendText(text) }
}

func reportCall(id, tool, arguments string) func(*turn) error {
	return func(tr *turn) error { return tr.SendToolCall(id, tool, arguments) }
}

func reportInput(id, tool, arguments string) func(*turn) error {
	return func(tr *turn) error { return tr.SendToolInput(id, tool, arguments) }
}

func reportResult(id string, isFailed bool) func(*turn) error {
	return func(tr *turn) error { return tr.SendToolResult(id, isFailed) }
}

func TestAThoughtAndAMessageEndTheMessageBeforeThem(t *testing.T) {
	frames := sendAll(t,
		reportText("hello "), reportText("world"),
		func(tr *turn) error { return tr.SendThought("thinking") },
		reportText("after thought"),
		func(tr *turn) error { return tr.SendMessage("standalone") },
		reportText("next"))

	var ids []string
	for _, frame := range frames {
		ids = append(ids, frame.GetAgentMessageChunk().GetMessageId()+frame.GetAgentThoughtChunk().GetMessageId())
	}
	if want := []string{"m1", "m1", "t2", "m2", "m3", "m4"}; !slices.Equal(ids, want) {
		t.Errorf("the ids of the messages are %q, want %q", ids, want)
	}
}

func TestACallIsShownWithTheTitleAndTheKindOfItsTool(t *testing.T) {
	frames := sendAll(t, reportCall("c1", "note_write", ""), reportCall("c2", "note_read", `{"path":"b.md"}`), reportCall("c3", "WebSearch", ""))

	want := []struct {
		title  string
		kind   contract.ToolKind
		status contract.ToolCallStatus
	}{
		{"note_write", contract.ToolKind_TOOL_KIND_EDIT, contract.ToolCallStatus_TOOL_CALL_STATUS_PENDING},
		{"Read note", contract.ToolKind_TOOL_KIND_READ, contract.ToolCallStatus_TOOL_CALL_STATUS_IN_PROGRESS},
		{"WebSearch", contract.ToolKind_TOOL_KIND_OTHER, contract.ToolCallStatus_TOOL_CALL_STATUS_PENDING},
	}
	if len(frames) != len(want) {
		t.Fatalf("%d frames were sent, want %d", len(frames), len(want))
	}
	for i, one := range want {
		if call := frames[i].GetToolCall(); call.GetTitle() != one.title || call.GetKind() != one.kind || call.GetStatus() != one.status {
			t.Errorf("the call %d is shown as %v, want %+v", i, call, one)
		}
	}
}

func TestTheWriteOfACallIsPreviewedOnceTwoHundredBytesOfItsArgumentsArrived(t *testing.T) {
	prefix := `{"path":"a.md","text":"`
	whole := prefix + strings.Repeat("z", 200-len(prefix))
	for name, one := range map[string]struct {
		id, tool, arguments string
		isPreviewed         bool
	}{
		"200 bytes":                  {"c1", "note_write", whole, true},
		"199 bytes":                  {"c1", "note_write", whole[:199], false},
		"no path":                    {"c1", "note_write", `{"text":"` + strings.Repeat("x", 220) + `"}`, false},
		"no text":                    {"c1", "note_write", `{"path":"a.md","other":"` + strings.Repeat("x", 220) + `"}`, false},
		"unknown call":               {"unknown", "note_write", whole, false},
		"a tool that writes nothing": {"c1", "note_read", whole, false},
	} {
		frames := sendAll(t, reportCall("c1", one.tool, ""), reportInput(one.id, one.tool, one.arguments))[1:]

		if !one.isPreviewed {
			if len(frames) != 0 {
				t.Errorf("%s: the preview %v was sent", name, frames)
			}
			continue
		}
		if len(frames) != 1 || len(frames[0].GetToolCallUpdate().GetDiffs()) != 1 || frames[0].GetToolCallUpdate().GetDiffs()[0].GetPath() != "a.md" {
			t.Errorf("%s: the frames are %v, want one diff of a.md", name, frames)
		}
	}
}

func TestACallIsReportedNoMoreAfterItsResult(t *testing.T) {
	for isFailed, status := range map[bool]contract.ToolCallStatus{
		false: contract.ToolCallStatus_TOOL_CALL_STATUS_COMPLETED,
		true:  contract.ToolCallStatus_TOOL_CALL_STATUS_FAILED,
	} {
		frames := sendAll(t,
			reportCall("c1", "note_write", ""),
			reportCall("c1", "note_write", `{"path":"a.md","text":"done"}`),
			reportResult("c1", isFailed),
			reportResult("c1", !isFailed),
			reportCall("c1", "note_write", `{"path":"a.md"}`),
			reportInput("c1", "note_write", `{"path":"a.md","text":"`+strings.Repeat("z", 500)),
			reportResult("unknown", true))

		if len(frames) != 3 || frames[1].GetToolCallUpdate().GetStatus() != contract.ToolCallStatus_TOOL_CALL_STATUS_IN_PROGRESS ||
			frames[2].GetToolCallUpdate().GetStatus() != status {
			t.Errorf("failed %v: the frames are %v, want the call, its arguments and %v", isFailed, frames, status)
		}
	}
}

func TestTheArgumentsOfACallAreDescribedByTheirSubject(t *testing.T) {
	readTool := &tools.ToolInfo{Name: "note_read", Title: "Read note", Effect: tools.ReadOnly}
	for name, one := range map[string]struct {
		tool      *tools.ToolInfo
		arguments string
		contents  int
		paths     []string
	}{
		"no arguments":     {readTool, "", 0, nil},
		"no subject":       {readTool, "{}", 0, nil},
		"a listed tool":    {readTool, `{"path":"x.md"}`, 1, []string{"x.md"}},
		"an unlisted tool": {nil, `{"path":"x.md"}`, 1, nil},
	} {
		content, locations := describeArguments(toolarguments.Codec{}, one.tool, one.arguments)

		var paths []string
		for _, location := range locations {
			if location.GetLine() != 0 {
				t.Errorf("%s: the location is at the line %d", name, location.GetLine())
			}
			paths = append(paths, location.GetPath())
		}
		if len(content) != one.contents || !slices.Equal(paths, one.paths) {
			t.Errorf("%s: described as %v at %q, want %d contents at %q", name, content, paths, one.contents, one.paths)
		}
	}
}

func TestAMessageThatCannotBeSentKeepsItsError(t *testing.T) {
	boom := errors.New("send failed")
	tr := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return boom })

	if err := tr.SendMessage("oops"); !errors.Is(err, boom) || !errors.Is(tr.sendErr, boom) {
		t.Errorf("SendMessage err = %v, sendErr = %v", err, tr.sendErr)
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
	for i := range 10 {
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
		case 9:
			deps.Sessions = nil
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
		if !isTryNext || wait != 0 || err.Error() != connection.ReasonUnavailable.String() {
			t.Errorf("err = %v, want try-next wait 0, unavailable", err)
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

func TestTheEndOfARunIsReportedAsItsReasonOrAsAMessage(t *testing.T) {
	for name, one := range map[string]struct {
		output, stderr string
		waitErr        error
		texts          []string
		reason         contract.StopReason
	}{
		"the program fails": {
			stderr: "noise\nerror: not signed in\n", waitErr: errors.New("exit status 2"), texts: []string{"not signed in"},
		},
		"the program has no vault": {
			output: `{"type":"system","subtype":"init","mcp_servers":[]}` + "\n",
			texts:  []string{"the agent was started without this vault"},
		},
		"the program reaches its limit of turns": {
			output: `{"type":"result","is_error":true,"subtype":"error_max_turns"}` + "\n",
			reason: contract.StopReason_STOP_REASON_MAX_TURN_REQUESTS,
		},
	} {
		deps := newValidDeps()
		deps.Tools = &stubTools{listed: []*tools.ToolInfo{{Name: "note_read"}}}
		deps.Launcher = &stubLauncher{proc: &stubProcess{output: io.NopCloser(strings.NewReader(one.output)), stderr: one.stderr, waitErr: one.waitErr}}
		r, err := New(deps)
		if err != nil {
			t.Fatal(err)
		}
		var texts []string

		done, err := r.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(frame *contract.TaskFrame) error {
			texts = append(texts, frame.GetAgentMessageChunk().GetText())
			return nil
		})

		if connection.IsStop(err) != (len(one.texts) != 0) || done.GetStopReason() != one.reason || !slices.Equal(texts, one.texts) {
			t.Errorf("%s: RunTask = %v, %v after %q, want %v after %q", name, done, err, texts, one.reason, one.texts)
		}
	}
}

func TestAnAnswerThatFailsReturnsTheErrorTheProgramWrote(t *testing.T) {
	deps := newValidDeps()
	deps.Launcher = &stubLauncher{proc: &stubProcess{
		output: io.NopCloser(strings.NewReader("")), stderr: "error: not signed in\n", waitErr: errors.New("exit status 2"),
	}}
	r, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}

	answer, err := r.Answer(t.Context(), connection.Call{}, "", "hi")

	if answer != "" || err == nil || err.Error() != "not signed in" {
		t.Errorf("Answer = %q, %v, want the error of the program", answer, err)
	}
}

func (*memorySessions) ForgetVault(string) {}

type memorySessions struct{ byKey map[string]string }

func (m *memorySessions) Get(key string) string { return m.byKey[key] }

func (m *memorySessions) Set(key, session string) { m.byKey[key] = session }

type savedSessions struct{ data []byte }

func (s *savedSessions) ReadCache(context.Context, string) ([]byte, bool, error) {
	return s.data, s.data != nil, nil
}

func (s *savedSessions) WriteCache(_ context.Context, _ string, data []byte) error {
	s.data = data
	return nil
}

func createSavedRequest(parent, answer string) *contract.TaskRequest {
	return &contract.TaskRequest{
		Conversation: "chat", VaultId: "vault", Prompt: "new question",
		SavedTurn: &contract.SavedTurn{ParentId: parent, AnswerId: answer},
		History: []*contract.HistoryMessage{
			{Role: contract.HistoryRole_HISTORY_ROLE_PERSON, Text: "previous question"},
			{Role: contract.HistoryRole_HISTORY_ROLE_AGENT, Text: "previous answer"},
		},
	}
}

type recordedLauncher struct {
	calls []ports.Launch
}

func (l *recordedLauncher) Launch(_ context.Context, args ports.Launch) (ports.Process, error) {
	l.calls = append(l.calls, args)
	if len(l.calls) == 3 {
		return &stubProcess{output: io.NopCloser(strings.NewReader("")), stderr: "Error: No conversation found with session ID: session-1", waitErr: errors.New("exit 1")}, nil
	}
	return &stubProcess{output: io.NopCloser(strings.NewReader(`{"type":"system","subtype":"init","session_id":"session-1"}` + "\n"))}, nil
}

func TestResumeASavedSessionAfterRestart(t *testing.T) {
	cache := &savedSessions{}
	launcher := &recordedLauncher{}
	for _, request := range []*contract.TaskRequest{createSavedRequest("", "one"), createSavedRequest("one", "two"), createSavedRequest("two", "three")} {
		deps := newValidDeps()
		deps.Launcher = launcher
		deps.Bindings = contract.NewSessionStore(func(string) contract.SessionCache { return cache })
		runner, err := New(deps)
		if err != nil {
			t.Fatal(err)
		}
		_, err = runner.RunTask(t.Context(), connection.Call{ConnectionID: "conn"}, request, func(*contract.TaskFrame) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		if err := runner.Close(); err != nil {
			t.Fatal(err)
		}
	}
	calls := launcher.calls
	if len(calls) != 4 || !slices.Contains(calls[1].Args, "session-1") || calls[1].Input != "new question" ||
		!slices.Contains(calls[2].Args, "session-1") || slices.Contains(calls[3].Args, "--resume") || !strings.Contains(calls[3].Input, "previous answer") {
		t.Fatalf("runs = %+v", calls)
	}
}
