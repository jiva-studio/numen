package task_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/internal/adapter/codexcli"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/internal/adapter/tempdir"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/internal/adapter/toolarguments"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/usecase/runs"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/usecase/task"
)

func newRuns() *runs.Runs { return runs.New(tempdir.Folders{Pattern: "numen-codex-tasks-*"}) }

type noSettings struct{}

func (noSettings) ExecutablePath() string { return "" }

type stubFinder struct{ path string }

func (f stubFinder) Find(string) string { return f.path }

type recordingCommands struct {
	mu        sync.Mutex
	specs     []task.Spec
	answerErr error
	onRelease func() error
}

func (c *recordingCommands) MakeToolsCommand(spec task.Spec) task.Command {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.specs = append(c.specs, spec)
	return task.Command{Path: spec.Program, Stdin: spec.Prompt, Release: c.onRelease}
}

func (c *recordingCommands) MakeAnswerCommand(spec task.Spec) (task.Command, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.specs = append(c.specs, spec)
	if c.answerErr != nil {
		return task.Command{}, c.answerErr
	}
	return task.Command{Path: spec.Program, Stdin: spec.Prompt, Release: c.onRelease}, nil
}

type scriptedLauncher struct {
	mu       sync.Mutex
	commands []task.Command
	runs     []func(context.Context, task.Command) (task.Process, error)
}

func (l *scriptedLauncher) Start(ctx context.Context, cmd task.Command) (task.Process, error) {
	l.mu.Lock()
	l.commands = append(l.commands, cmd)
	idx := len(l.commands) - 1
	var fn func(context.Context, task.Command) (task.Process, error)
	if idx < len(l.runs) {
		fn = l.runs[idx]
	} else if len(l.runs) > 0 {
		fn = l.runs[len(l.runs)-1]
	}
	l.mu.Unlock()
	if fn != nil {
		return fn(ctx, cmd)
	}
	return &stubProcess{stdout: `{"type":"item.completed","item":{"type":"agent_message","text":"Raised beds."}}` + "\n"}, nil
}

type stubProcess struct {
	stdout  string
	stderr  string
	waitErr error
	blockOn <-chan struct{}
}

func (p *stubProcess) Output() io.ReadCloser {
	if p.blockOn != nil {
		return &blockingReader{done: p.blockOn}
	}
	return io.NopCloser(strings.NewReader(p.stdout))
}

func (p *stubProcess) Stderr() string { return p.stderr }
func (p *stubProcess) Wait() error    { return p.waitErr }

type blockingReader struct{ done <-chan struct{} }

func (b *blockingReader) Read([]byte) (int, error) {
	<-b.done
	return 0, io.EOF
}

func (b *blockingReader) Close() error { return nil }

type gardenTools struct {
	listed  []*tools.ToolInfo
	listErr error
}

func (g gardenTools) ListTools(context.Context) (tools.ToolList, error) {
	if g.listErr != nil {
		return tools.ToolList{}, g.listErr
	}
	if g.listed != nil {
		return tools.ToolList{Tools: g.listed}, nil
	}
	return tools.ToolList{Tools: []*tools.ToolInfo{{Name: "note_read", Title: "Read a note", Effect: tools.ReadOnly}}}, nil
}

func (gardenTools) InvokeTool(context.Context, tools.Call) (*tools.CallResponse, error) {
	return &tools.CallResponse{}, nil
}

// stuckServer serves the tools at an address and fails to stop serving them.
type stuckServer struct {
	serveErr error
	closeErr error
}

func (s stuckServer) Serve(context.Context, []*tools.ToolInfo, task.Invoke) (task.ServedTools, error) {
	if s.serveErr != nil {
		return nil, s.serveErr
	}
	return stuckTools{err: s.closeErr}, nil
}

type stuckTools struct{ err error }

func (stuckTools) GetURL() string                { return "http://127.0.0.1:4100/mcp" }
func (stuckTools) GetToken() string              { return "orchard-token" }
func (s stuckTools) Close(context.Context) error { return s.err }

// A turn that the program answered ends with its answer though the tools could not stop being served; the
// failure is returned when the plugin closes.
func TestAFailureToStopServingTheToolsKeepsTheAnswerOfTheTurn(t *testing.T) {
	stuck := errors.New("the tool server did not stop")
	cmds := &recordingCommands{}
	launcher := &scriptedLauncher{}
	runner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: cmds, Launcher: launcher,
		Tools: gardenTools{}, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{closeErr: stuck}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var texts []string

	done, err := runner.RunTask(t.Context(), connection.Call{ConnectionID: "conn-orchard"}, &contract.TaskRequest{Prompt: "How are the beds?"},
		func(frame *contract.TaskFrame) error {
			texts = append(texts, frame.GetAgentMessageChunk().GetText())
			return nil
		})

	if err != nil || done.GetStopReason() != contract.StopReason_STOP_REASON_END_TURN || len(texts) != 1 || texts[0] != "Raised beds." {
		t.Errorf("RunTask = %v, %v after %q, want the end of the turn with its answer", done, err, texts)
	}
	if len(cmds.specs) != 1 || cmds.specs[0].ToolsURL != "http://127.0.0.1:4100/mcp" {
		t.Errorf("tools spec = %+v", cmds.specs)
	}
	if len(launcher.commands) != 1 || launcher.commands[0].Token != "orchard-token" || launcher.commands[0].Dir == "" || launcher.commands[0].Path != "/opt/codex" {
		t.Errorf("launched command = %+v", launcher.commands)
	}
	if err := runner.Close(); !errors.Is(err, stuck) {
		t.Errorf("Close = %v, want the failure to stop serving the tools", err)
	}
}

func TestRunTaskThreadsRetriesAndErrorPaths(t *testing.T) {
	// 1. Missing program returns TryNextError and DetectConnections returns empty.
	missingRunner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: ""}, Commands: &recordingCommands{},
		Launcher: &scriptedLauncher{}, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if found, err := missingRunner.DetectConnections(t.Context(), connection.Call{}); err != nil || found == nil || len(found) != 0 {
		t.Errorf("DetectConnections missing = (%v, %v)", found, err)
	}
	if _, err := missingRunner.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); err == nil {
		t.Error("RunTask with missing program succeeded")
	} else if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("RunTask missing program = %v, want TryNextError", err)
	}

	// 2. ListTools error and Serve error return StopError.
	listFailRunner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: &recordingCommands{},
		Launcher: &scriptedLauncher{}, Tools: gardenTools{listErr: errors.New("list failed")}, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := listFailRunner.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); !connection.IsStop(err) {
		t.Errorf("RunTask listTools error = %v, want StopError", err)
	}

	serveFailRunner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: &recordingCommands{},
		Launcher: &scriptedLauncher{}, Tools: gardenTools{}, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{serveErr: errors.New("serve failed")}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := serveFailRunner.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); !connection.IsStop(err) {
		t.Errorf("RunTask serveTools error = %v, want StopError", err)
	}

	// 3. MakeAnswerCommand error when Tools is nil returns StopError.
	cmdFailRunner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"},
		Commands:  &recordingCommands{answerErr: errors.New("mkcmd failed")},
		Launcher:  &scriptedLauncher{},
		Arguments: toolarguments.Codec{}, ToolServer: stuckServer{},
		Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cmdFailRunner.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); !connection.IsStop(err) {
		t.Errorf("RunTask makeTaskCommand error = %v, want StopError", err)
	}

	// 4. Thread continuation, retry on gone thread, and no retry when no thread was resumed.
	cmds := &recordingCommands{}
	launcher := &scriptedLauncher{
		runs: []func(context.Context, task.Command) (task.Process, error){
			// Run 0: first turn of conv-1 starts thread-1 (with benign stderr warning while reports > 0).
			func(context.Context, task.Command) (task.Process, error) {
				return &stubProcess{
					stdout: `{"type":"thread.started","thread_id":"thread-1"}` + "\n" +
						`{"type":"item.completed","item":{"type":"agent_message","text":"First."}}` + "\n",
					stderr: "warning: benign stderr with report\n",
				}, nil
			},
			// Run 1: second turn of conv-1 fails before any output (thread gone).
			func(context.Context, task.Command) (task.Process, error) {
				return &stubProcess{stderr: "error: thread/resume: no rollout found\n", waitErr: errors.New("exit 1")}, nil
			},
			// Run 2: retry of second turn of conv-1 with empty thread succeeds.
			func(context.Context, task.Command) (task.Process, error) {
				return &stubProcess{
					stdout: `{"type":"thread.started","thread_id":"thread-2"}` + "\n" +
						`{"type":"item.completed","item":{"type":"agent_message","text":"Second."}}` + "\n",
				}, nil
			},
			// Run 3: the first turn of a new conversation reports the failure once.
			func(context.Context, task.Command) (task.Process, error) {
				return &stubProcess{stderr: "error: thread/resume: no rollout found\n"}, nil
			},
		},
	}
	runner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: cmds,
		Launcher: launcher, Tools: gardenTools{listed: []*tools.ToolInfo{}}, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	call := connection.Call{ConnectionID: "conn-1"}
	if _, err := runner.RunTask(t.Context(), call, &contract.TaskRequest{Prompt: "p1", Conversation: "conv-1"}, func(*contract.TaskFrame) error { return nil }); err != nil {
		t.Fatalf("turn 1: %v", err)
	}
	var retryTexts []string
	if _, err := runner.RunTask(t.Context(), call, &contract.TaskRequest{Prompt: "p2", Conversation: "conv-1"}, func(f *contract.TaskFrame) error {
		retryTexts = append(retryTexts, f.GetAgentMessageChunk().GetText())
		return nil
	}); err != nil || !slices.Equal(retryTexts, []string{"Second."}) {
		t.Fatalf("turn 2 (retry): texts=%q err=%v, want the answer of the new thread alone", retryTexts, err)
	}
	var failureFrames []string
	if _, err := runner.RunTask(t.Context(), call, &contract.TaskRequest{Prompt: "p3", Conversation: "conv-2"}, func(f *contract.TaskFrame) error {
		failureFrames = append(failureFrames, f.GetAgentMessageChunk().GetText())
		return nil
	}); !connection.IsStop(err) || !slices.Equal(failureFrames, []string{"thread/resume: no rollout found"}) {
		t.Fatalf("turn 3 (no retry): frames=%q err=%v", failureFrames, err)
	}
	if len(cmds.specs) != 4 ||
		cmds.specs[0].Thread != "" || !cmds.specs[0].IsKept ||
		cmds.specs[1].Thread != "thread-1" || !cmds.specs[1].IsKept ||
		cmds.specs[2].Thread != "" || !cmds.specs[2].IsKept ||
		cmds.specs[3].Thread != "" || !cmds.specs[3].IsKept {
		t.Errorf("recorded specs = %+v", cmds.specs)
	}
}

func TestTheErrorOfSendingAFrameEndsTheTask(t *testing.T) {
	errClosed := errors.New("chat closed")
	for name, process := range map[string]*stubProcess{
		"the answer":              {stdout: `{"type":"item.completed","item":{"type":"agent_message","text":"Raised beds."}}` + "\n"},
		"plain output":            {stdout: "Raised beds.\n"},
		"the reason of a failure": {stderr: "error: not signed in\n", waitErr: errors.New("exit 1")},
	} {
		launcher := &scriptedLauncher{runs: []func(context.Context, task.Command) (task.Process, error){
			func(context.Context, task.Command) (task.Process, error) { return process, nil },
		}}
		runner, err := task.New(task.Dependencies{
			Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: new(recordingCommands),
			Launcher: launcher, Tools: gardenTools{}, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
		})
		if err != nil {
			t.Fatal(err)
		}

		done, err := runner.RunTask(t.Context(), connection.Call{ConnectionID: "conn-1"}, &contract.TaskRequest{Prompt: "p"},
			func(*contract.TaskFrame) error { return errClosed })

		if done != nil || !errors.Is(err, errClosed) {
			t.Errorf("%s: RunTask = %v, %v, want %v", name, done, err, errClosed)
		}
	}
}

func TestARejectedFrameDoesNotKeepTheThreadForTheNextTurn(t *testing.T) {
	commands := &recordingCommands{}
	launcher := &scriptedLauncher{
		runs: []func(context.Context, task.Command) (task.Process, error){
			func(context.Context, task.Command) (task.Process, error) {
				return &stubProcess{stdout: `{"type":"thread.started","thread_id":"first"}` + "\nanswer\n"}, nil
			},
		},
	}
	runner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: commands,
		Launcher: launcher, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	request := &contract.TaskRequest{Conversation: "chat", Prompt: "Question?"}
	closed := errors.New("chat closed")
	if _, err := runner.RunTask(t.Context(), connection.Call{}, request, func(*contract.TaskFrame) error { return closed }); !errors.Is(err, closed) {
		t.Fatalf("first turn = %v, want the closed chat error", err)
	}
	if _, err := runner.RunTask(t.Context(), connection.Call{}, request, func(*contract.TaskFrame) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if len(commands.specs) != 2 || commands.specs[1].Thread != "" {
		t.Errorf("turns = %+v, want the second to start without a thread", commands.specs)
	}
}

func TestAReportedThreadIsForgottenWhenTheProgramFails(t *testing.T) {
	commands := &recordingCommands{}
	launcher := &scriptedLauncher{runs: []func(context.Context, task.Command) (task.Process, error){
		func(context.Context, task.Command) (task.Process, error) {
			return &stubProcess{
				stdout: `{"type":"thread.started","thread_id":"incomplete"}` + "\n",
				stderr: "error: not signed in\n", waitErr: errors.New("exit 1"),
			}, nil
		},
	}}
	runner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: commands,
		Launcher: launcher, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	request := &contract.TaskRequest{Conversation: "chat", Prompt: "Question"}
	for range 2 {
		var messages []string
		done, err := runner.RunTask(t.Context(), connection.Call{}, request, func(frame *contract.TaskFrame) error {
			messages = append(messages, frame.GetAgentMessageChunk().GetText())
			return nil
		})
		if done != nil || !connection.IsStop(err) || !slices.Equal(messages, []string{"not signed in"}) {
			t.Fatalf("RunTask = %v, %v, messages = %q", done, err, messages)
		}
	}
	if len(commands.specs) != 2 || commands.specs[1].Thread != "" {
		t.Errorf("the second turn must start fresh, got %v", commands.specs)
	}
}

type invokingServer struct{}

func (invokingServer) Serve(ctx context.Context, _ []*tools.ToolInfo, invoke task.Invoke) (task.ServedTools, error) {
	if _, err := invoke(ctx, "note_read", []byte(`{"path":"garden.md"}`)); err != nil {
		return nil, err
	}
	return stuckTools{}, nil
}

func TestTheRunnerDoesNotRetryAfterAToolCallWithoutAFrame(t *testing.T) {
	launcher := &scriptedLauncher{runs: []func(context.Context, task.Command) (task.Process, error){
		func(context.Context, task.Command) (task.Process, error) {
			return &stubProcess{stdout: `{"type":"thread.started","thread_id":"first"}` + "\n"}, nil
		},
		func(context.Context, task.Command) (task.Process, error) {
			return &stubProcess{stderr: "error: thread/resume: no rollout found\n", waitErr: errors.New("exit 1")}, nil
		},
	}}
	commands := &recordingCommands{}
	runner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: commands, Launcher: launcher,
		Tools: gardenTools{}, Arguments: toolarguments.Codec{}, ToolServer: invokingServer{}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runner.Close(); err != nil {
			t.Error(err)
		}
	})
	request := &contract.TaskRequest{Conversation: "chat", Prompt: "Question"}
	send := func(*contract.TaskFrame) error { return nil }
	if _, err := runner.RunTask(t.Context(), connection.Call{}, request, send); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.RunTask(t.Context(), connection.Call{}, request, send); !connection.IsStop(err) {
		t.Errorf("resumed turn = %v, want a stop", err)
	}
	if len(commands.specs) != 2 || commands.specs[1].Thread != "first" {
		t.Errorf("turns = %v, want one attempt to resume", commands.specs)
	}
}

func TestAnswerReturnsCommandAndReleaseErrors(t *testing.T) {
	failure := errors.New("cannot prepare the command")
	commands := &recordingCommands{answerErr: failure}
	launcher := &scriptedLauncher{}
	runner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: commands,
		Launcher: launcher, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Answer(t.Context(), connection.Call{}, "", "hi"); !errors.Is(err, failure) || len(launcher.commands) != 0 {
		t.Errorf("Answer = %v after %d launches, want the preparation error before launch", err, len(launcher.commands))
	}
	commands.answerErr = nil
	releaseErr := errors.New("cannot release the command")
	commands.onRelease = func() error { return releaseErr }
	if _, err := runner.Answer(t.Context(), connection.Call{}, "", "hi"); !errors.Is(err, releaseErr) {
		t.Errorf("Answer = %v, want the release error", err)
	}
}

func TestAnswerAndRunProgramBranches(t *testing.T) {
	// Missing program in Answer returns error.
	missingRunner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: ""}, Commands: &recordingCommands{},
		Launcher: &scriptedLauncher{}, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := missingRunner.Answer(t.Context(), connection.Call{}, "", "hi"); err == nil {
		t.Error("Answer with missing program succeeded")
	}

	released := 0
	cmds := &recordingCommands{
		onRelease: func() error {
			released++
			return nil
		},
	}
	blockCh := make(chan struct{})
	launcher := &scriptedLauncher{
		runs: []func(context.Context, task.Command) (task.Process, error){
			// 0: Normal answer.
			func(context.Context, task.Command) (task.Process, error) {
				return &stubProcess{stdout: "  direct answer \n", stderr: "   "}, nil
			},
			// 1: Empty output returns errEmptyResponse.
			func(context.Context, task.Command) (task.Process, error) {
				return &stubProcess{stdout: "   \n"}, nil
			},
			// 2: Wait error returns failure reason.
			func(context.Context, task.Command) (task.Process, error) {
				return &stubProcess{stderr: "error: rate limited\n", waitErr: errors.New("exit 1")}, nil
			},
			// 3: Launcher.Start error returns TryNextError.
			func(context.Context, task.Command) (task.Process, error) {
				return nil, errors.New("spawn failed")
			},
			// 4: Blocked process canceled when runner.Close() is called.
			func(ctx context.Context, _ task.Command) (task.Process, error) {
				close(blockCh)
				return &stubProcess{blockOn: ctx.Done()}, nil
			},
		},
	}
	runner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: cmds,
		Launcher: launcher, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}

	if got, err := runner.Answer(t.Context(), connection.Call{}, "inst", "prompt"); err != nil || got != "direct answer\n" {
		t.Errorf("Answer 0 = (%q, %v), want direct answer", got, err)
	}
	if _, err := runner.Answer(t.Context(), connection.Call{}, "", "prompt"); err == nil {
		t.Error("Answer 1 (empty) succeeded, want error")
	}
	if _, err := runner.Answer(t.Context(), connection.Call{}, "", "prompt"); err == nil || err.Error() != "rate limited" {
		t.Errorf("Answer 2 (waitErr) = %v, want rate limited", err)
	}
	if _, err := runner.Answer(t.Context(), connection.Call{}, "", "prompt"); err == nil {
		t.Error("Answer 3 (startErr) succeeded, want error")
	} else if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 {
		t.Errorf("Answer 3 (startErr) = %v, want immediate fallback", err)
	}
	if released != 4 {
		t.Errorf("released = %d, want 4", released)
	}

	errCh := make(chan error, 1)
	go func() {
		_, err := runner.Answer(t.Context(), connection.Call{}, "", "prompt")
		errCh <- err
	}()
	<-blockCh
	if err := runner.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-errCh; err == nil {
		t.Error("Answer 4 interrupted by Close succeeded, want error")
	}
	if _, err := runner.Answer(t.Context(), connection.Call{}, "", "prompt"); err == nil {
		t.Error("Answer after Close succeeded, want error")
	}
	if _, err := runner.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil }); !connection.IsStop(err) {
		t.Errorf("RunTask after Close = %v, want StopError", err)
	}
}

const overlongLineScript = `echo $$ > "$0"; head -c 5000000 /dev/zero | tr '\0' a; echo; yes '{"type":"turn.started"}'`

// shellCommands runs overlongLineScript for every run; the script writes its process group to groupFile.
type shellCommands struct{ groupFile string }

func (c shellCommands) MakeToolsCommand(task.Spec) task.Command {
	return task.Command{Path: "/bin/sh", Args: []string{"-c", overlongLineScript, c.groupFile}}
}

func (c shellCommands) MakeAnswerCommand(task.Spec) (task.Command, error) {
	return task.Command{Path: "/bin/sh", Args: []string{"-c", overlongLineScript, c.groupFile}}, nil
}

func isProcessGroupRunning(t *testing.T, group string) bool {
	t.Helper()
	return exec.CommandContext(t.Context(), "/bin/sh", "-c", "kill -0 -"+group+" 2>/dev/null").Run() == nil
}

func TestAnswerEndsAfterAnOverlongOutputLine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the program is a shell script")
	}
	groupFile := filepath.Join(t.TempDir(), "group")
	runner, err := task.New(task.Dependencies{
		Settings: noSettings{}, Finder: stubFinder{path: "/bin/sh"}, Commands: shellCommands{groupFile: groupFile},
		Launcher: codexcli.Launcher{}, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runner.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	answered := make(chan error, 1)
	go func() {
		_, err := runner.Answer(ctx, connection.Call{}, "", "Summarize the note Entropy.")
		answered <- err
	}()

	select {
	case err = <-answered:
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatalf("Answer did not return within 10 s after the program wrote a line over the limit and kept writing; canceled, it returned %v", <-answered)
	}
	if err == nil || !strings.Contains(err.Error(), "too long") {
		t.Errorf("Answer error = %v, want one that says the output line was too long", err)
	}
	group, err := os.ReadFile(groupFile)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for isProcessGroupRunning(t, strings.TrimSpace(string(group))) {
		select {
		case <-deadline:
			t.Fatal("the program of the run is still running after Answer returned")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// slowTools lists no tool and keeps the time by which the list has to be there.
type slowTools struct {
	gardenTools
	deadline time.Time
}

func (s *slowTools) ListTools(ctx context.Context) (tools.ToolList, error) {
	s.deadline, _ = ctx.Deadline()
	<-ctx.Done()
	return tools.ToolList{}, ctx.Err()
}

func TestATaskStopsWhenTheHostDoesNotListItsToolsInTenSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		host := &slowTools{}
		launcher := &scriptedLauncher{}
		runner, err := task.New(task.Dependencies{
			Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: &recordingCommands{}, Launcher: launcher,
			Tools: host, Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
		})
		if err != nil {
			t.Fatal(err)
		}
		limited, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		want, _ := limited.Deadline()

		_, err = runner.RunTask(t.Context(), connection.Call{}, &contract.TaskRequest{Prompt: "hi"}, func(*contract.TaskFrame) error { return nil })

		if !connection.IsStop(err) || len(launcher.commands) != 0 || !host.deadline.Equal(want) {
			t.Errorf("RunTask = %v after %d runs, the tools had to be listed by %v, want a stop without a run at %v", err, len(launcher.commands), host.deadline, want)
		}
	})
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

func TestResumeASavedThreadAfterRestart(t *testing.T) {
	cache := &savedSessions{}
	commands := &recordingCommands{}
	launcher := &scriptedLauncher{runs: []func(context.Context, task.Command) (task.Process, error){
		func(context.Context, task.Command) (task.Process, error) {
			return &stubProcess{stdout: `{"type":"thread.started","thread_id":"thread-1"}` + "\n"}, nil
		},
		func(context.Context, task.Command) (task.Process, error) {
			return &stubProcess{stdout: `{"type":"thread.started","thread_id":"thread-1"}` + "\n"}, nil
		},
		func(context.Context, task.Command) (task.Process, error) {
			return &stubProcess{stderr: "error: thread/resume: no rollout found", waitErr: errors.New("exit 1")}, nil
		},
		func(context.Context, task.Command) (task.Process, error) {
			return &stubProcess{stdout: `{"type":"thread.started","thread_id":"thread-2"}` + "\n"}, nil
		},
	}}
	for _, request := range []*contract.TaskRequest{createSavedRequest("", "one"), createSavedRequest("one", "two"), createSavedRequest("two", "three")} {
		runner, err := task.New(task.Dependencies{
			Bindings: contract.NewSessionStore(func(string) contract.SessionCache { return cache }),
			Settings: noSettings{}, Finder: stubFinder{path: "/opt/codex"}, Commands: commands, Launcher: launcher,
			Arguments: toolarguments.Codec{}, ToolServer: stuckServer{}, Runs: newRuns(),
		})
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
	if len(commands.specs) != 4 || commands.specs[1].Thread != "thread-1" || commands.specs[1].Prompt != "new question" ||
		commands.specs[2].Thread != "thread-1" || commands.specs[3].Thread != "" || !strings.Contains(commands.specs[3].Prompt, "previous answer") {
		t.Fatalf("runs = %+v", commands.specs)
	}
}
