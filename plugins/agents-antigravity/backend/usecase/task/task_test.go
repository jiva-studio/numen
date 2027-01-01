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
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/internal/adapter/toolarguments"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/usecase/runs"
)

type noSettings struct{}

func (noSettings) ExecutablePath() string { return "" }

type stubProgram struct {
	path      string
	taskCmd   Command
	taskErr   error
	answerCmd Command
	answerErr error
}

func (p *stubProgram) Find(string) string { return p.path }
func (p *stubProgram) MakeTaskCommand(string, Run) (Command, error) {
	return p.taskCmd, p.taskErr
}
func (p *stubProgram) MakeAnswerCommand(string, Run) (Command, error) {
	return p.answerCmd, p.answerErr
}

type stubModels struct{ model string }

func (m stubModels) ResolveModel(context.Context, string, string, string) string { return m.model }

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
}

func (s *stubServed) GetURL() string              { return s.url }
func (s *stubServed) GetToken() string            { return s.token }
func (s *stubServed) Close(context.Context) error { return s.closeErr }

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
	proc Process
	err  error
}

func (l *stubLauncher) Start(_ context.Context, _ Command) (Process, error) {
	if l.err != nil {
		return nil, l.err
	}
	return l.proc, nil
}

func newValidDeps() Dependencies {
	return Dependencies{
		Settings:  noSettings{},
		Program:   &stubProgram{path: "/usr/bin/agy"},
		Models:    stubModels{model: "gemini-3"},
		Launcher:  &stubLauncher{proc: &stubProcess{output: io.NopCloser(strings.NewReader(""))}},
		Tools:     &stubTools{},
		Arguments: toolarguments.Codec{}, ToolServer: &stubToolServer{served: &stubServed{url: "http://127.0.0.1:9999", token: "tok"}},
		Runs: runs.New(),
	}
}

func TestTurnFramesAndDescriptions(t *testing.T) {
	readTool := &tools.ToolInfo{Name: "note_read", Title: "Read note", Effect: tools.ReadOnly}
	writeTool := &tools.ToolInfo{Name: "note_write", Title: "", Effect: tools.ReadWrite}
	listed := map[string]*tools.ToolInfo{"note_read": readTool, "note_write": writeTool}

	var frames []*contract.TaskFrame
	tr := newTurn(listed, toolarguments.Codec{}, func(f *contract.TaskFrame) error {
		frames = append(frames, f)
		return nil
	})

	if err := tr.SendText("a"); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendText("b"); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendMessage("mid"); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendText("c"); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolCall("note_write", `{"path":"a.md"}`); err != nil {
		t.Fatal(err)
	}
	if err := tr.SendToolCall("note_read", `{"path":"b.md"}`); err != nil {
		t.Fatal(err)
	}
	if err := tr.finishCalls(); err != nil {
		t.Fatal(err)
	}

	if len(frames) != 8 {
		t.Fatalf("frames = %d, want 8", len(frames))
	}
	if frames[0].GetAgentMessageChunk().GetMessageId() != "m1" ||
		frames[1].GetAgentMessageChunk().GetMessageId() != "m1" ||
		frames[2].GetAgentMessageChunk().GetMessageId() != "m2" ||
		frames[3].GetAgentMessageChunk().GetMessageId() != "m3" {
		t.Errorf("unexpected message IDs: %v", frames[:4])
	}
	if frames[4].GetToolCall().GetToolCallId() != "c1" ||
		frames[4].GetToolCall().GetTitle() != "note_write" ||
		frames[4].GetToolCall().GetKind() != contract.ToolKind_TOOL_KIND_EDIT ||
		frames[5].GetToolCall().GetToolCallId() != "c2" ||
		frames[5].GetToolCall().GetTitle() != "Read note" ||
		frames[5].GetToolCall().GetKind() != contract.ToolKind_TOOL_KIND_READ ||
		frames[6].GetToolCallUpdate().GetStatus() != contract.ToolCallStatus_TOOL_CALL_STATUS_COMPLETED ||
		frames[7].GetToolCallUpdate().GetToolCallId() != "c2" {
		t.Errorf("unexpected tool frames: %+v", frames[4:])
	}

	// describeTool and describeArguments edge cases.
	title, kind := describeTool(nil, "Web")
	if title != "Web" || kind != contract.ToolKind_TOOL_KIND_OTHER {
		t.Errorf("describeTool(nil) = (%q, %v)", title, kind)
	}
	if c, l := describeArguments(toolarguments.Codec{}, readTool, ""); c != nil || l != nil {
		t.Errorf("describeArguments(empty) = (%v, %v)", c, l)
	}
	if c, l := describeArguments(toolarguments.Codec{}, nil, `{"path":"x.md"}`); l != nil || len(c) != 1 {
		t.Errorf("describeArguments(unlisted) = (%v, %v)", c, l)
	}
	if c, l := describeArguments(toolarguments.Codec{}, readTool, `{"path":"x.md"}`); len(l) != 1 || l[0].GetPath() != "x.md" || l[0].GetLine() != 0 || len(c) != 1 {
		t.Errorf("describeArguments(listed) = (%v, %v)", c, l)
	}
	if c, l := describeArguments(toolarguments.Codec{}, readTool, `{}`); c != nil || l != nil {
		t.Errorf("describeArguments(empty obj) = (%v, %v)", c, l)
	}

	// finishCalls and SendMessage propagate send errors.
	boom := errors.New("send boom")
	errTurn := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return boom })
	if err := errTurn.SendMessage("x"); !errors.Is(err, boom) || !errors.Is(errTurn.sendErr, boom) {
		t.Errorf("SendMessage err = %v, sendErr = %v", err, errTurn.sendErr)
	}
	errTurn2 := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return nil })
	if err := errTurn2.SendToolCall("x", ""); err != nil {
		t.Fatal(err)
	}
	errTurn2.send = func(*contract.TaskFrame) error { return boom }
	if err := errTurn2.finishCalls(); !errors.Is(err, boom) {
		t.Errorf("finishCalls err = %v, want boom", err)
	}
}

func TestSessionsAndFailureHelpers(t *testing.T) {
	if maxSessions != 64 {
		t.Fatalf("maxSessions = %d, want 64", maxSessions)
	}
	var s sessions
	if got := s.get(""); got != "" {
		t.Errorf("get empty = %q", got)
	}
	s.set("", "s0")
	s.set("k0", "")
	if len(s.order) != 0 {
		t.Errorf("order = %v, want empty", s.order)
	}
	for i := range maxSessions {
		s.set("k"+strconv.Itoa(i), "s"+strconv.Itoa(i))
	}
	s.set("k0", "s0-new")
	s.set("k64", "s64")
	if s.get("k0") != "s0-new" || s.get("k1") != "" || s.get("k64") != "s64" {
		t.Errorf("LRU state mismatch: k0=%q k1=%q k64=%q", s.get("k0"), s.get("k1"), s.get("k64"))
	}

	fallback := errors.New("exit 1")
	if got := getFailureMessage(fallback, "  "); got != "exit 1" {
		t.Errorf("blank = %q", got)
	}
	if got := getFailureMessage(fallback, "a\nError: denied\nb"); got != "denied" {
		t.Errorf("error prefix = %q", got)
	}
	if got := getFailureMessage(fallback, "error:"); got != "error:" {
		t.Errorf("exact error: = %q", got)
	}
	if got := getFailureMessage(fallback, "a\n  last  "); got != "last" {
		t.Errorf("last line = %q", got)
	}
}

func TestRunnerNewDetectRunTaskAndAnswer(t *testing.T) {
	if listLimit != 10*time.Second || maxLine != 4<<20 {
		t.Fatalf("constants = (%v, %d)", listLimit, maxLine)
	}
	for i := range 7 {
		deps := newValidDeps()
		switch i {
		case 0:
			deps.Settings = nil
		case 1:
			deps.Program = nil
		case 2:
			deps.Models = nil
		case 3:
			deps.Launcher = nil
		case 4:
			deps.ToolServer = nil
		case 5:
			deps.Runs = nil
		case 6:
			deps.Arguments = nil
		}
		if _, err := New(deps); err == nil {
			t.Errorf("case %d: expected error for missing dep", i)
		}
	}

	// DetectConnections returns non-nil empty slice when missing.
	depsMissing := newValidDeps()
	depsMissing.Program = &stubProgram{path: ""}
	rMissing, err := New(depsMissing)
	if err != nil {
		t.Fatal(err)
	}
	detected, err := rMissing.DetectConnections(t.Context(), connection.Call{})
	if err != nil || detected == nil || len(detected) != 0 {
		t.Errorf("DetectConnections(missing) = (%#v, %v)", detected, err)
	}
	if _, err := rMissing.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); err == nil {
		t.Error("expected missing program error")
	} else if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("RunTask missing = (tryNext=%v wait=%v)", isTryNext, wait)
	}
	if _, err := rMissing.Answer(t.Context(), connection.Call{}, "hi"); !errors.Is(err, errNotInstalled) {
		t.Errorf("Answer missing = %v, want errNotInstalled", err)
	}

	// ListTools / Serve errors in RunTask.
	depsListErr := newValidDeps()
	depsListErr.Tools = &stubTools{listErr: errors.New("list err")}
	rListErr, err := New(depsListErr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rListErr.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); !connection.IsStop(err) {
		t.Errorf("list error = %v, want stop", err)
	}

	depsServeErr := newValidDeps()
	depsServeErr.Tools = &stubTools{listed: []*tools.ToolInfo{{Name: "n"}}}
	depsServeErr.ToolServer = &stubToolServer{err: errors.New("serve err")}
	rServeErr, err := New(depsServeErr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rServeErr.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); !connection.IsStop(err) {
		t.Errorf("serve error = %v, want stop", err)
	}

	// Answer error paths: closed runner, MakeAnswerCommand error, launch error, release error, canceled ctx, happy path.
	depsAns := newValidDeps()
	releaseErr := errors.New("release failed")
	depsAns.Program = &stubProgram{
		path:      "/usr/bin/agy",
		answerCmd: Command{Path: "/usr/bin/agy", Release: func() error { return releaseErr }},
	}
	depsAns.Launcher = &stubLauncher{proc: &stubProcess{output: io.NopCloser(strings.NewReader("hello\n"))}}
	rAns, err := New(depsAns)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rAns.Answer(t.Context(), connection.Call{}, "hi"); !errors.Is(err, releaseErr) {
		t.Errorf("Answer release error = %v, want releaseErr", err)
	}

	depsAns2 := newValidDeps()
	cmdErr := errors.New("cmd err")
	depsAns2.Program = &stubProgram{path: "/usr/bin/agy", answerErr: cmdErr}
	rAns2, err := New(depsAns2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rAns2.Answer(t.Context(), connection.Call{}, "hi"); !errors.Is(err, cmdErr) {
		t.Errorf("MakeAnswerCommand err = %v, want cmdErr", err)
	}

	depsAns3 := newValidDeps()
	depsAns3.Launcher = &stubLauncher{err: errors.New("start fail")}
	rAns3, err := New(depsAns3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rAns3.Answer(t.Context(), connection.Call{}, "hi"); err == nil {
		t.Error("expected start error")
	} else if _, isTryNext := connection.IsTryNext(err); !isTryNext {
		t.Errorf("start err = %v, want try-next", err)
	}

	// Canceled ctx during Answer returns context.Canceled.
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	depsAns4 := newValidDeps()
	depsAns4.Launcher = &stubLauncher{proc: &stubProcess{output: io.NopCloser(strings.NewReader("hello\n"))}}
	rAns4, err := New(depsAns4)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rAns4.Answer(canceled, connection.Call{}, "hi"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled Answer = %v, want context.Canceled", err)
	}

	// Closed runner returns runs.ErrClosed.
	if err := rAns4.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := rAns4.Answer(t.Context(), connection.Call{}, "hi"); !errors.Is(err, runs.ErrClosed) {
		t.Errorf("closed Answer = %v, want runs.ErrClosed", err)
	}
}

func TestReadOutputRunSinkAndReleaseTools(t *testing.T) {
	// runSink SetSession and Stop rules.
	var recorded []string
	sink := &runSink{output: &collector{}, record: func(s string) { recorded = append(recorded, s) }}
	sink.SetSession("")
	sink.SetSession("s1")
	if len(recorded) != 1 || recorded[0] != "s1" {
		t.Errorf("recorded = %v", recorded)
	}
	sink.Stop(stoppedDone)
	if sink.reason != "" {
		t.Errorf("Stop(done) set reason %q", sink.reason)
	}
	sink.Stop("first")
	sink.Stop("second")
	if sink.reason != "first" {
		t.Errorf("reason = %q, want first", sink.reason)
	}
	(&runSink{output: &collector{}}).SetSession("s2") // nil record does not panic

	// readOutput handles >64KB line, JSON event, plain text, and handler error.
	longLine := strings.Repeat("x", 70*1024) + "\n"
	c := &collector{}
	res := readOutput(strings.NewReader(longLine), &runSink{output: c})
	if !res.isWritten || res.scanErr != nil || res.handleErr != nil || len(c.text.String()) != 70*1024+1 {
		t.Errorf("long line readOutput = %+v len=%d", res, len(c.text.String()))
	}

	// JSON event sets isWritten = true.
	evLine := `{"type":"text","text":"hi"}` + "\n"
	resEv := readOutput(strings.NewReader(evLine), &runSink{output: &collector{}})
	if !resEv.isWritten {
		t.Errorf("event readOutput isWritten = false")
	}

	// Handler error stops scanning and is returned in handleErr.
	boom := errors.New("handler boom")
	errTurn := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return boom })
	resErr := readOutput(strings.NewReader("line1\nline2\n"), &runSink{output: errTurn})
	if !errors.Is(resErr.handleErr, boom) {
		t.Errorf("handleErr = %v, want boom", resErr.handleErr)
	}

	// getRunReason cases.
	if got := getRunReason(&runSink{isFinished: true}, readResult{}, errors.New("wait err"), "stderr"); got != "" {
		t.Errorf("finished getRunReason = %q, want empty", got)
	}
	if got := getRunReason(&runSink{}, readResult{isWritten: false}, nil, "stderr msg"); got != "stderr msg" {
		t.Errorf("no output + stderr = %q, want stderr msg", got)
	}
	if got := getRunReason(&runSink{}, readResult{isWritten: true}, nil, "stderr msg"); got != "" {
		t.Errorf("written + stderr = %q, want empty", got)
	}

	// releaseTools records close error and returns it from Close().
	closeErr := errors.New("endpoint close fail")
	deps := newValidDeps()
	deps.Tools = &stubTools{listed: []*tools.ToolInfo{{Name: "n"}}}
	deps.ToolServer = &stubToolServer{served: &stubServed{url: "http://127.0.0.1:9999", token: "t", closeErr: closeErr}}
	r, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); !errors.Is(err, closeErr) {
		t.Errorf("Close() = %v, want closeErr", err)
	}
}

func newOutputRunner(t *testing.T, proc *stubProcess) *Runner {
	t.Helper()
	deps := newValidDeps()
	deps.Launcher = &stubLauncher{proc: proc}
	r, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAFailedRunSendsItsReasonAsAMessageAndStops(t *testing.T) {
	for name, proc := range map[string]*stubProcess{
		"the used up quota": {output: io.NopCloser(strings.NewReader(`{"stopped":"the used up quota"}` + "\n"))},
		"not signed in": {
			output: io.NopCloser(strings.NewReader("")), stderr: "error: not signed in\nAvailable models:\n  Model One\n", waitErr: errors.New("exit status 1"),
		},
		"Eligibility check failed: 503": {output: io.NopCloser(strings.NewReader(
			`{"event":"result","result":{"status":"ERROR","response":"","error":"Eligibility check failed: 503"}}` + "\n"))},
	} {
		var texts []string

		_, err := newOutputRunner(t, proc).RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(frame *contract.TaskFrame) error {
			texts = append(texts, frame.GetAgentMessageChunk().GetText())
			return nil
		})

		if !connection.IsStop(err) || !slices.Equal(texts, []string{name}) {
			t.Errorf("RunTask = %v after %q, want a stop after %q", err, texts, name)
		}
	}
}

func TestTheStreamedAnswerIsSentOnceAndALineThatIsNoEventIsText(t *testing.T) {
	var texts []string
	runner := newOutputRunner(t, &stubProcess{output: io.NopCloser(strings.NewReader(
		`{"event":"step_update","step_update":{"step_type":"agent_response","text_delta":"ok"}}` + "\n" +
			"plain line\n" +
			`{"event":"result","result":{"status":"SUCCESS","response":"ok"}}` + "\n"))})

	done, err := runner.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(frame *contract.TaskFrame) error {
		texts = append(texts, frame.GetAgentMessageChunk().GetText())
		return nil
	})

	if err != nil || done.GetStopReason() != contract.StopReason_STOP_REASON_END_TURN || !slices.Equal(texts, []string{"ok", "plain line\n"}) {
		t.Errorf("RunTask = %v, %v after %q", done, err, texts)
	}
}

func TestAnAnswerThatFailsOrIsBlankIsAnError(t *testing.T) {
	for want, proc := range map[string]*stubProcess{
		"not signed in":          {output: io.NopCloser(strings.NewReader("")), stderr: "error: not signed in\n", waitErr: errors.New("exit status 2")},
		errEmptyResponse.Error(): {output: io.NopCloser(strings.NewReader(" \n"))},
	} {
		answer, err := newOutputRunner(t, proc).Answer(t.Context(), connection.Call{}, "hi")

		if answer != "" || err == nil || err.Error() != want {
			t.Errorf("Answer = %q, %v, want the error %q", answer, err, want)
		}
	}
}

// stopRecorder starts one program and records whether its context had ended when the program was waited for.
type stopRecorder struct {
	ctx       context.Context
	isStopped bool
}

func (s *stopRecorder) Start(ctx context.Context, _ Command) (Process, error) {
	s.ctx = ctx
	return s, nil
}

func (*stopRecorder) Output() io.ReadCloser { return io.NopCloser(strings.NewReader("one\ntwo\n")) }
func (*stopRecorder) Stderr() string        { return "" }
func (s *stopRecorder) Wait() error {
	s.isStopped = s.ctx.Err() != nil
	return nil
}

func TestTheProgramIsStoppedOnlyWhenAFrameCannotBeSent(t *testing.T) {
	for _, sendErr := range []error{nil, errors.New("the chat is closed")} {
		program := new(stopRecorder)
		deps := newValidDeps()
		deps.Launcher = program
		subject, err := New(deps)
		if err != nil {
			t.Fatal(err)
		}

		_, err = subject.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return sendErr })

		if !errors.Is(err, sendErr) || program.isStopped != (sendErr != nil) {
			t.Errorf("a send that returns %v: RunTask = %v, the program is stopped: %v", sendErr, err, program.isStopped)
		}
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

type recordedProgram struct {
	stubProgram
	calls []Run
}

func (p *recordedProgram) MakeTaskCommand(_ string, run Run) (Command, error) {
	p.calls = append(p.calls, run)
	return Command{}, nil
}

type recordedLauncher struct{ calls int }

func (l *recordedLauncher) Start(context.Context, Command) (Process, error) {
	l.calls++
	if l.calls == 3 {
		return &stubProcess{output: io.NopCloser(strings.NewReader("")), stderr: "conversation not found", waitErr: errors.New("exit 1")}, nil
	}
	return &stubProcess{output: io.NopCloser(strings.NewReader(`{"event":"init","conversation_id":"session-1"}` + "\n"))}, nil
}

func TestResumeASavedConversationAfterRestart(t *testing.T) {
	cache := &savedSessions{}
	program := &recordedProgram{stubProgram: stubProgram{path: "/usr/bin/agy"}}
	launcher := &recordedLauncher{}
	for _, request := range []*contract.TaskRequest{createSavedRequest("", "one"), createSavedRequest("one", "two"), createSavedRequest("two", "three"), createSavedRequest("older", "four")} {
		deps := newValidDeps()
		deps.Program = program
		deps.Bindings = contract.NewSessionStore(func(string) contract.SessionCache { return cache })
		deps.Launcher = launcher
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
	calls := program.calls
	if len(calls) != 5 || calls[1].Session != "session-1" || calls[1].Prompt != "new question" ||
		calls[2].Session != "session-1" || calls[3].Session != "" || !strings.Contains(calls[3].Prompt, "previous answer") ||
		calls[4].Session != "" || !strings.Contains(calls[4].Prompt, "previous answer") {
		t.Fatalf("runs = %+v", calls)
	}
}
