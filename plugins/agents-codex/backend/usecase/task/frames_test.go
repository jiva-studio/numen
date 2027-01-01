package task

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/internal/adapter/tempdir"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/internal/adapter/toolarguments"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/usecase/runs"
)

func TestTheFailureMessageIsTheErrorTheProgramWroteElseItsLastLine(t *testing.T) {
	baseErr := errors.New("exit 1")
	if got := getFailureMessage(baseErr, "  \n  "); got != "exit 1" {
		t.Errorf("getFailureMessage empty output = %q, want exit 1", got)
	}
	if got := getFailureMessage(baseErr, "info: starting\n  Error:  bad token \ntrailing"); got != "bad token" {
		t.Errorf("getFailureMessage error line = %q, want bad token", got)
	}
	if got := getFailureMessage(baseErr, "error:\nlast line of stderr\n"); got != "last line of stderr" {
		t.Errorf("getFailureMessage fallback line = %q, want last line of stderr", got)
	}
}

func TestThreadScope(t *testing.T) {
	var store sessions
	key := getSessionKey("vault", "chat", "agent", "codex", "model")
	store.record(t.Context(), key, "thread")
	for _, other := range []string{
		getSessionKey("other", "chat", "agent", "codex", "model"),
		getSessionKey("vault", "other", "agent", "codex", "model"),
		getSessionKey("vault", "chat", "other", "codex", "model"),
		getSessionKey("vault", "chat", "agent", "codex", "other"),
		getSessionKey("vault", "", "agent", "codex", "model"),
	} {
		if got := store.get(other); got != "" {
			t.Fatalf("another scope retrieved %q", got)
		}
	}
	if got := store.get(getSessionKey("vault", "chat", "agent", "codex", "model")); got != "thread" {
		t.Fatalf("thread = %q, want thread", got)
	}
	store.forget(key)
	if got := store.get(key); got != "" || len(store.order) != 0 {
		t.Fatalf("forgotten thread = %q, order = %v", got, store.order)
	}
}

func TestForgettingOneThreadKeepsTheOtherInOrder(t *testing.T) {
	var store sessions
	store.record(t.Context(), "one", "first")
	store.record(t.Context(), "two", "second")
	store.forget("one")
	if store.get("two") != "second" || !slices.Equal(store.order, []thread{{key: "two", id: "second"}}) {
		t.Errorf("remaining thread = %q, order = %v", store.get("two"), store.order)
	}
}

func TestForgetVaultRejectsLateThreadAndKeepsOtherVaults(t *testing.T) {
	runner := &Runner{deps: Dependencies{}, threads: sessions{}}
	key := getSessionKey("one", "chat", "agent", "codex", "model")
	other := getSessionKey("one-more", "chat", "agent", "codex", "model")
	ctx, finish := runner.threads.begin(t.Context(), "one")
	defer finish()
	otherContext, finishOther := runner.threads.begin(t.Context(), "one-more")
	runner.threads.record(ctx, key, "old")
	runner.threads.record(t.Context(), other, "keep")
	if err := runner.ForgetVault(t.Context(), "one"); err != nil {
		t.Fatal(err)
	}
	runner.threads.record(ctx, key, "late")
	if ctx.Err() == nil || otherContext.Err() != nil || runner.threads.get(key) != "" || runner.threads.get(other) != "keep" {
		t.Fatal("the deleted vault retained a thread or the other vault lost one")
	}
	if !slices.Equal(runner.threads.order, []thread{{key: other, id: "keep"}}) {
		t.Errorf("thread order = %v, want only the other vault", runner.threads.order)
	}
	finishOther()
	if !errors.Is(otherContext.Err(), context.Canceled) || len(runner.threads.active) != 1 {
		t.Errorf("finished task: context = %v, active tasks = %d", otherContext.Err(), len(runner.threads.active))
	}
}

func TestResumeRequiresMissingThreadBeforeWork(t *testing.T) {
	const missing = "thread/resume: no rollout found"
	frames := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return nil })
	if !isThreadGone(t.Context(), frames, missing, nil) {
		t.Fatal("missing thread before work must allow a fresh turn")
	}
	if isThreadGone(t.Context(), frames, "connection closed", nil) {
		t.Fatal("uncertain failure must stop the turn")
	}
	if isThreadGone(t.Context(), frames, missing, errors.New("launch failed")) {
		t.Fatal("a failed launch must stop the retry")
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if isThreadGone(canceled, frames, missing, nil) {
		t.Fatal("a canceled run must stop the retry")
	}
	frames.RecordThread("resumed")
	if isThreadGone(t.Context(), frames, missing, nil) {
		t.Fatal("an announced thread must stop the retry")
	}
	frames = newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return nil })
	if err := frames.SendText("A partial answer"); err != nil {
		t.Fatal(err)
	}
	if isThreadGone(t.Context(), frames, missing, nil) {
		t.Fatal("a partial answer must stop the retry")
	}
	frames = newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return nil })
	frames.hasInvokedTool.Store(true)
	if isThreadGone(t.Context(), frames, missing, nil) {
		t.Fatal("tool invocation must stop the retry even before the first frame")
	}
}

func TestSessionsKeepMostRecentThreadsUpToLimit(t *testing.T) {
	var store sessions
	store.record(t.Context(), "", "t-empty")
	store.record(t.Context(), "k-empty", "")
	if got := store.get(""); got != "" {
		t.Errorf("get empty = %q, want empty", got)
	}
	if got := store.get("k-empty"); got != "" || len(store.order) != 0 {
		t.Errorf("after ignored sets: get=%q order=%v", got, store.order)
	}

	const limit = 64
	for i := range limit {
		store.record(t.Context(), "k"+strconv.Itoa(i), "t"+strconv.Itoa(i))
	}
	// Refresh k0 so it moves to the end of the order and k1 becomes the oldest.
	store.record(t.Context(), "k0", "t0-updated")
	if store.get("k1") != "t1" || len(store.order) != limit {
		t.Fatalf("refresh lost a thread: k1 = %q, order = %v", store.get("k1"), store.order)
	}
	store.record(t.Context(), "k-extra", "t-extra")

	if len(store.order) != limit {
		t.Fatalf("len(order) = %d, want %d", len(store.order), limit)
	}
	if got := store.get("k0"); got != "t0-updated" {
		t.Errorf("get(k0) = %q, want t0-updated", got)
	}
	if got := store.get("k1"); got != "" {
		t.Errorf("get(k1) = %q, want evicted empty", got)
	}
	if got := store.get("k-extra"); got != "t-extra" {
		t.Errorf("get(k-extra) = %q, want t-extra", got)
	}
}

func TestTurnFramesTrackMessagesThoughtsAndToolCalls(t *testing.T) {
	var sent []string
	var sendErr error
	listed := indexTools([]*tools.ToolInfo{
		{Name: "note_read", Title: "Read a note", Effect: tools.ReadOnly},
		{Name: "note_write", Title: "", Effect: tools.ReadWrite},
	})
	frames := newTurn(listed, toolarguments.Codec{}, func(frame *contract.TaskFrame) error {
		if sendErr != nil {
			return sendErr
		}
		switch u := frame.GetUpdate().(type) {
		case *contract.TaskFrame_AgentMessageChunk:
			sent = append(sent, fmt.Sprintf("msg %s:%s", u.AgentMessageChunk.GetMessageId(), u.AgentMessageChunk.GetText()))
		case *contract.TaskFrame_AgentThoughtChunk:
			sent = append(sent, fmt.Sprintf("thought %s:%s", u.AgentThoughtChunk.GetMessageId(), u.AgentThoughtChunk.GetText()))
		case *contract.TaskFrame_ToolCall:
			tc := u.ToolCall
			var locs []string
			for _, l := range tc.GetLocations() {
				locs = append(locs, l.GetPath())
			}
			sent = append(sent, fmt.Sprintf("call %s:%s:%s:%s:%v:%v", tc.GetToolCallId(), tc.GetTitle(), tc.GetKind(), tc.GetStatus(), tc.GetContent(), locs))
		case *contract.TaskFrame_ToolCallUpdate:
			tu := u.ToolCallUpdate
			sent = append(sent, fmt.Sprintf("update %s:%s:%v", tu.GetToolCallId(), tu.GetStatus(), tu.GetContent()))
		}
		return nil
	})

	frames.RecordThread("thread-1")
	if frames.thread != "thread-1" || frames.isSent {
		t.Fatalf("thread=%q isSent=%v", frames.thread, frames.isSent)
	}

	if err := frames.SendText("hello "); err != nil {
		t.Fatal(err)
	}
	if !frames.isSent {
		t.Error("the first message did not mark the turn as sent")
	}
	if err := frames.SendText("world"); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendThought("thinking 1"); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendThought("thinking 2"); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendMessage("standalone"); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendText("after standalone"); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendToolCall("c1", "note_read", ""); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendToolCall("c1", "note_read", `{"path":"a.md","query":"beds"}`); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendToolResult("c1", false); err != nil {
		t.Fatal(err)
	}
	// Repeat calls after finish and unknown tool results are ignored.
	if err := frames.SendToolCall("c1", "note_read", `{}`); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendToolResult("c1", true); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendToolResult("unknown", false); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendToolCall("c2", "note_write", `{"count":1}`); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendToolResult("c2", true); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendToolCall("c3", "custom_tool", `{"path":"b.md"}`); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendText("before the result"); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendToolCall("c4", "note_read", ""); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendText("after the call"); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendToolResult("c3", false); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendText("after the result"); err != nil {
		t.Fatal(err)
	}
	if err := frames.SendMessage("separate"); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"msg m1:hello ",
		"msg m1:world",
		"thought t2:thinking 1",
		"thought t2:thinking 2",
		"msg m2:standalone",
		"msg m3:after standalone",
		"call c1:Read a note:TOOL_KIND_READ:TOOL_CALL_STATUS_PENDING:[]:[]",
		"update c1:TOOL_CALL_STATUS_IN_PROGRESS:[beds]",
		"update c1:TOOL_CALL_STATUS_COMPLETED:[]",
		"call c2:note_write:TOOL_KIND_EDIT:TOOL_CALL_STATUS_IN_PROGRESS:[]:[]",
		"update c2:TOOL_CALL_STATUS_FAILED:[]",
		"call c3:custom_tool:TOOL_KIND_OTHER:TOOL_CALL_STATUS_IN_PROGRESS:[b.md]:[]",
		"msg m4:before the result",
		"call c4:Read a note:TOOL_KIND_READ:TOOL_CALL_STATUS_PENDING:[]:[]",
		"msg m5:after the call",
		"update c3:TOOL_CALL_STATUS_COMPLETED:[]",
		"msg m6:after the result",
		"msg m7:separate",
	}
	if !slices.Equal(sent, want) {
		t.Errorf("sent =\n%v\nwant\n%v", sent, want)
	}

	sinkErr := errors.New("sink closed")
	sendErr = sinkErr
	if err := frames.SendMessage("fail"); !errors.Is(err, sinkErr) || !errors.Is(frames.sendErr, sinkErr) {
		t.Errorf("SendMessage error = %v, sendErr = %v, want %v", err, frames.sendErr, sinkErr)
	}
}

type pathOnlyArguments struct{}

func (pathOnlyArguments) ReadSubject([]byte) (string, string) {
	return "", "a.md"
}

func TestAListedToolShowsOnlyTheLocationGivenByItsArguments(t *testing.T) {
	listed := &tools.ToolInfo{Name: "note_read"}
	content, locations := describeArguments(toolarguments.Codec{}, listed, `{"query":"beds"}`)
	if !slices.Equal(content, []string{"beds"}) || len(locations) != 0 {
		t.Errorf("query alone gave content %v and locations %v", content, locations)
	}
	content, locations = describeArguments(toolarguments.Codec{}, listed, `{"path":"a.md"}`)
	if !slices.Equal(content, []string{"a.md"}) || len(locations) != 1 || locations[0].GetPath() != "a.md" || locations[0].GetLine() != 0 {
		t.Errorf("path gave content %v and locations %v, want a.md without a line number", content, locations)
	}
	content, locations = describeArguments(pathOnlyArguments{}, listed, `{"path":"a.md"}`)
	if content != nil || len(locations) != 1 || locations[0].GetPath() != "a.md" {
		t.Errorf("path alone gave content %v and locations %v", content, locations)
	}
	content, locations = describeArguments(pathOnlyArguments{}, listed, "")
	if content != nil || locations != nil {
		t.Errorf("empty input gave content %v and locations %v", content, locations)
	}
}

func TestScanOutputCountsReportsAndHandlesLargeLines(t *testing.T) {
	largeText := strings.Repeat("x", 70000)
	input := strings.Join([]string{
		`{"type":"thread.started","thread_id":"th-1"}`,
		`{"type":"item.completed","item":{"type":"agent_message","text":"` + largeText + `"}}`,
		`{"type":"item.completed","item":{"type":"reasoning","text":"thought"}}`,
		`{"type":"item.started","item":{"id":"i1","type":"mcp_tool_call","name":"t","arguments":{}}}`,
		`{"type":"item.completed","item":{"id":"i1","type":"mcp_tool_call","status":"completed"}}`,
		"   ",
		"plain line",
	}, "\n") + "\n"

	var col collector
	res := scanOutput(strings.NewReader(input), &col)
	if res.sendErr != nil || res.scanErr != nil || res.reports != 5 {
		t.Fatalf("scanOutput = %+v, want 5 reports and no errors", res)
	}
	if got := col.text.String(); got != largeText+"plain line\n" {
		t.Errorf("collector text len = %d, want %d", len(got), len(largeText+"plain line\n"))
	}

	const limit = 4194304
	longest := strings.Repeat("y", limit-1) + "\n"
	if res := scanOutput(strings.NewReader(longest), new(collector)); res.scanErr != nil {
		t.Errorf("scanOutput of a line of the limit = %v", res.scanErr)
	}
	if res := scanOutput(strings.NewReader("y"+longest), new(collector)); !errors.Is(res.scanErr, bufio.ErrTooLong) {
		t.Errorf("scanOutput of a line over the limit = %v, want bufio.ErrTooLong", res.scanErr)
	}
}

func TestAClosedSinkStopsReadingAtTheFirstRejectedReport(t *testing.T) {
	failure := errors.New("closed sink")
	for _, line := range []string{`{"type":"item.completed","item":{"type":"agent_message","text":"First."}}`, "First."} {
		frames := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return failure })
		result := scanOutput(strings.NewReader(line+"\nSecond.\n"), frames)
		if !errors.Is(result.sendErr, failure) || result.reports != 1 || !result.hasFailed() {
			t.Errorf("scanOutput(%q) = %+v, want the first report and its failure", line, result)
		}
	}
}

func TestTheTaskPreservesStopErrorsAndDistinguishesRunCancellation(t *testing.T) {
	failure := connection.NewStopError(connection.ReasonInvalidRequest)
	frames := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return nil })
	if done, err := endTask(t.Context(), t.Context(), frames, "", failure); done != nil || !errors.Is(err, failure) {
		t.Errorf("endTask = %v, %v, want the original stop error", done, err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if done, err := endTask(t.Context(), canceled, frames, "", nil); done != nil || !connection.IsStop(err) {
		t.Errorf("endTask = %v, %v, want a stop after the run was canceled", done, err)
	}
	if err := readFailure(canceled, failure); !errors.Is(err, context.Canceled) {
		t.Errorf("readFailure = %v, want the caller's cancellation", err)
	}
}

func TestWriteInstructionsAndWritePromptFormatting(t *testing.T) {
	listed := []*tools.ToolInfo{
		{Name: "t1", Instructions: []string{"First.", "Second."}},
		{Name: "t2", Instructions: []string{"Second.", "Third."}},
	}
	instructions := writeInstructions(listed)
	if instructions != "First. Second. Third." {
		t.Fatalf("writeInstructions = %q", instructions)
	}

	prompt := writePrompt(instructions, &contract.TaskRequest{
		Prompt: "Question?",
		ContextNotes: []*contract.ContextNote{
			{Path: "Garden/Beds.md", Title: "Beds", Text: "Oak."},
			{Path: "Garden/Soil.md", Title: "", Text: "Clay."},
		},
	})
	want := "First. Second. Third.\n\nThe note Garden/Beds.md (Beds):\n\nOak.\n\nThe note Garden/Soil.md:\n\nClay.\n\nQuestion?"
	if prompt != want {
		t.Errorf("writePrompt = %q, want %q", prompt, want)
	}

	if got := joinParagraphs("  ", "one", "\n\t", "two", ""); got != "one\n\ntwo" {
		t.Errorf("joinParagraphs = %q, want one\\n\\ntwo", got)
	}
}

type noopFinder struct{}

func (noopFinder) Find(string) string { return "/opt/codex" }

type noopCommands struct{}

func (noopCommands) MakeToolsCommand(spec Spec) Command { return Command{Path: spec.Program} }
func (noopCommands) MakeAnswerCommand(spec Spec) (Command, error) {
	return Command{Path: spec.Program}, nil
}

type noopLauncher struct{}

func (noopLauncher) Start(context.Context, Command) (Process, error) { return nil, nil }

type noopServer struct{}

func (noopServer) Serve(context.Context, []*tools.ToolInfo, Invoke) (ServedTools, error) {
	return nil, nil
}

func TestRunnerNewDependenciesAndReadFailure(t *testing.T) {
	validDeps := Dependencies{
		Settings: noSettings{}, Finder: noopFinder{}, Commands: noopCommands{},
		Launcher: noopLauncher{}, Arguments: toolarguments.Codec{}, ToolServer: noopServer{}, Runs: runs.New(tempdir.Folders{Pattern: "numen-codex-tasks-*"}),
	}
	for name, mutate := range map[string]func(*Dependencies){
		"no settings":    func(d *Dependencies) { d.Settings = nil },
		"no finder":      func(d *Dependencies) { d.Finder = nil },
		"no commands":    func(d *Dependencies) { d.Commands = nil },
		"no launcher":    func(d *Dependencies) { d.Launcher = nil },
		"no tool server": func(d *Dependencies) { d.ToolServer = nil },
		"no arguments":   func(d *Dependencies) { d.Arguments = nil },
		"no runs":        func(d *Dependencies) { d.Runs = nil },
	} {
		deps := validDeps
		mutate(&deps)
		if _, err := New(deps); err == nil {
			t.Errorf("%s: New accepted missing dependency", name)
		}
	}

	// readFailure preserves TryNext and Stop errors and wraps others into StopError.
	tryNext := connection.NewTryNextError(connection.ReasonUnavailable, 0)
	if got := readFailure(t.Context(), tryNext); !errors.Is(got, tryNext) {
		t.Errorf("readFailure(tryNext) = %v", got)
	}
	if got := readFailure(t.Context(), errors.New("other")); !connection.IsStop(got) {
		t.Errorf("readFailure(other) = %v, want StopError", got)
	}
}

type noSettings struct{}

func (noSettings) ExecutablePath() string { return "" }
