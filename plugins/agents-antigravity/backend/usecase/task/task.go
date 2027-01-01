// Package task runs the Antigravity program: a prompt turn of acp.task, with the tools of the host
// served to the program, and a single answer with no tool for llm.complete.
package task

import (
	"bufio"
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/events"
)

const (
	// listLimit is how long the host has to list the tools of a task.
	listLimit = 10 * time.Second
	// maxLine is the longest line of output the program may write.
	maxLine = 4 << 20
	// stoppedDone is the reason the program gives for a run that finished.
	stoppedDone = "done"
)

var (
	errNotInstalled        = errors.New("antigravity is not installed")
	errMissingConversation = errors.New("conversation not found")
	errNoOutput            = errors.New("the program ended without output")
	errEmptyResponse       = errors.New("the program ended the answer with no text")
)

// Settings is what the runner reads of the settings of the plugin.
type Settings interface {
	ExecutablePath() string
}

// Dependencies are what a Runner needs. Without Tools, a task is served no tool.
type Dependencies struct {
	Bindings   *contract.SessionStore
	Settings   Settings
	Program    Program
	Models     Models
	Launcher   Launcher
	Tools      Tools
	ToolServer ToolServer
	Arguments  Arguments
	Runs       Runs
}

// Runner starts the program for each task and answer, and keeps the session of each conversation.
type Runner struct {
	deps     Dependencies
	sessions sessions
}

// New creates a Runner, and refuses dependencies that are missing.
func New(deps Dependencies) (*Runner, error) {
	if deps.Settings == nil || deps.Program == nil || deps.Models == nil || deps.Launcher == nil || deps.ToolServer == nil || deps.Arguments == nil ||
		deps.Runs == nil {
		return nil, errors.New("task: every dependency but the tools is required")
	}
	return &Runner{deps: deps, sessions: sessions{mu: sync.Mutex{}, byKey: nil, order: nil}}, nil
}

var _ contract.Runner = (*Runner)(nil)

// FindProgram returns the program to run, or none when it is not installed: the executable path of the
// settings when it is runnable, else the program found on the machine.
func (r *Runner) FindProgram() string {
	return r.deps.Program.Find(r.deps.Settings.ExecutablePath())
}

// RunTask runs the program on one prompt turn and sends what it reports as frames. The program may call
// the tools of the host the plugin lists without asking; the turns of one conversation of one connection
// continue one conversation of the program. A program that is not installed is a failure to try the next
// connection after. A run that fails sends what the program said of the failure as a message of its own
// and stops. A canceled task returns the error of ctx.
func (r *Runner) RunTask(
	ctx context.Context, call connection.Call, request *contract.TaskRequest, send func(*contract.TaskFrame) error,
) (*contract.TaskDone, error) {
	program := r.FindProgram()
	if program == "" {
		return nil, connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	runCtx, end, err := r.deps.Runs.Begin(ctx)
	if err != nil {
		return nil, connection.NewStopError(connection.ReasonUnavailable)
	}
	defer end()

	listed, err := r.listTools(runCtx)
	if err != nil {
		return nil, readFailure(ctx, connection.NewStopError(connection.ReasonUnavailable))
	}
	frames := newTurn(indexTools(listed), r.deps.Arguments, send)
	served, err := r.serveTools(runCtx, listed, request, call.ConnectionID, frames)
	if err != nil {
		return nil, readFailure(ctx, connection.NewStopError(connection.ReasonUnavailable))
	}
	run := Run{
		Prompt: writePrompt(listed, request), Model: r.chooseModel(runCtx, program, call),
		Session: "", ToolsURL: "", ToolsToken: "",
	}
	if served != nil {
		defer r.releaseTools(ctx, served)
		run.ToolsURL, run.ToolsToken = served.GetURL(), served.GetToken()
	}
	binding, err := r.deps.Bindings.Begin(runCtx, request, call, program, run.Model)
	if err != nil {
		return nil, err
	}
	key := ""
	run.Session = binding.GetSessionID()
	if request.GetSavedTurn() == nil && request.GetConversation() != "" {
		key = strconv.Quote(request.GetVaultId()) + strconv.Quote(request.GetConversation()) + strconv.Quote(call.ConnectionID) + strconv.Quote(program) + strconv.Quote(run.Model)
		run.Session = r.sessions.get(key)
		r.sessions.set(key, "")
	}
	var sessionID string
	defer func() { r.deps.Runs.KeepError(binding.Finish(runCtx, sessionID)) }()
	if run.Session == "" {
		run.Prompt = writeHistoryPrompt(request, run.Prompt)
	}
	done, err := r.runSession(runCtx, program, run, request, frames)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil {
		sessionID = frames.session
		r.sessions.set(key, sessionID)
	}
	return done, err
}

func writeHistoryPrompt(request *contract.TaskRequest, prompt string) string {
	if history := contract.GetHistoryPrompt(request); history != "" {
		return history + "\n" + prompt
	}
	return prompt
}

func (r *Runner) runSession(ctx context.Context, program string, run Run, request *contract.TaskRequest, frames *turn) (*contract.TaskDone, error) {
	reason, err := runTurn(ctx, r, program, run, frames)
	if run.Session != "" && errors.Is(err, errMissingConversation) && ctx.Err() == nil && !frames.hasInvokedTool.Load() {
		run.Session = ""
		run.Prompt = writeHistoryPrompt(request, run.Prompt)
		reason, err = runTurn(ctx, r, program, run, frames)
	}
	if frames.sendErr != nil {
		return nil, frames.sendErr
	}
	if ctx.Err() != nil {
		return nil, connection.NewStopError(connection.ReasonUnavailable)
	}
	if err != nil {
		if frames.hasInvokedTool.Load() {
			return nil, connection.NewStopError(connection.ReasonUnavailable)
		}
		return nil, readFailure(ctx, err)
	}
	return endTurn(frames, reason)
}

func runTurn(ctx context.Context, r *Runner, program string, run Run, frames *turn) (string, error) {
	command, err := r.deps.Program.MakeTaskCommand(program, run)
	if err != nil {
		return "", connection.NewStopError(connection.ReasonUnavailable)
	}
	return r.runProgram(ctx, command, frames, func(session string) { frames.session = session })
}

func endTurn(frames *turn, reason string) (*contract.TaskDone, error) {
	if reason == "" {
		if err := frames.finishCalls(); err != nil {
			return nil, err
		}
		return &contract.TaskDone{StopReason: contract.StopReason_STOP_REASON_END_TURN}, nil
	}
	if err := frames.SendMessage(reason); err != nil {
		return nil, err
	}
	return nil, connection.NewStopError(connection.ReasonUnavailable)
}

func (r *Runner) releaseTools(ctx context.Context, served ServedTools) {
	r.deps.Runs.KeepError(served.Close(context.WithoutCancel(ctx)))
}

// Answer runs the program once on the prompt, with no tool, in an empty folder, and returns the text of
// its answer. A run that fails returns what the program said of it.
func (r *Runner) Answer(ctx context.Context, call connection.Call, prompt string) (string, error) {
	program := r.FindProgram()
	if program == "" {
		return "", errNotInstalled
	}
	runCtx, end, err := r.deps.Runs.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer end()
	command, err := r.deps.Program.MakeAnswerCommand(program, Run{
		Prompt: prompt, Model: r.chooseModel(runCtx, program, call), Session: "", ToolsURL: "", ToolsToken: "",
	})
	if err != nil {
		return "", err
	}
	answer := &collector{text: strings.Builder{}}
	reason, err := r.runProgram(runCtx, command, answer, nil)
	switch {
	case err != nil:
		return "", err
	case runCtx.Err() != nil:
		return "", runCtx.Err()
	case reason != "":
		return "", errors.New(reason)
	case strings.TrimSpace(answer.text.String()) == "":
		return "", errEmptyResponse
	}
	return answer.text.String(), nil
}

func (r *Runner) chooseModel(ctx context.Context, program string, call connection.Call) string {
	return r.deps.Models.ResolveModel(ctx, program, call.Options[llm.OptionModel], call.Options[llm.OptionReasoning])
}

// output is where what a run reports goes.
type output interface {
	SendText(text string) error
	SendToolCall(tool, arguments string) error
}

// runSink hands the reports of a run to its output, and keeps what the run says of itself.
type runSink struct {
	output
	record     func(string)
	reason     string
	isFinished bool
}

func (s *runSink) SetSession(session string) {
	if s.record != nil && session != "" {
		s.record(session)
	}
}

func (s *runSink) Stop(reason string) {
	if s.reason == "" && reason != stoppedDone {
		s.reason = reason
	}
}

func (s *runSink) Finish() { s.isFinished = true }

func (r *Runner) runProgram(ctx context.Context, command Command, out output, record func(string)) (reason string, err error) {
	if command.Release != nil {
		defer func() { err = errors.Join(err, command.Release()) }()
	}
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	proc, err := r.deps.Launcher.Start(runCtx, command)
	if err != nil {
		return "", connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	sink := &runSink{output: out, record: record, reason: "", isFinished: false}
	stdout := proc.Output()
	read := readOutput(stdout, sink)
	if sink.isFinished || read.handleErr != nil || read.scanErr != nil {
		stop()
	}
	waitErr := errors.Join(stdout.Close(), proc.Wait())
	if read.handleErr != nil {
		return "", read.handleErr
	}
	select {
	case <-ctx.Done():
		return "", nil
	default:
	}
	if isMissingConversation(read, waitErr, proc.Stderr()) {
		return "", errMissingConversation
	}
	return getRunReason(sink, read, waitErr, proc.Stderr()), nil
}

// readResult is what reading the output of a run found besides the reports.
type readResult struct {
	isWritten bool
	scanErr   error
	handleErr error
}

func isMissingConversation(read readResult, waitErr error, stderr string) bool {
	return waitErr != nil && !read.isWritten && read.scanErr == nil && strings.EqualFold(strings.TrimSpace(stderr), errMissingConversation.Error())
}

func readOutput(stdout io.Reader, sink *runSink) readResult {
	handler := events.New(sink)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(nil, maxLine)
	isWritten := false
	for !sink.isFinished && handler.Err() == nil && scanner.Scan() {
		line := scanner.Bytes()
		if event, isEvent := events.DecodeLine(line); isEvent {
			isWritten = true
			handler.Handle(event)
		} else if text := strings.TrimSpace(string(line)); text != "" {
			isWritten = true
			handler.SendText(text + "\n")
		}
	}
	return readResult{isWritten: isWritten, scanErr: scanner.Err(), handleErr: handler.Err()}
}

func getRunReason(sink *runSink, read readResult, waitErr error, stderr string) string {
	switch {
	case sink.reason != "":
		return sink.reason
	case sink.isFinished:
		return ""
	case read.scanErr != nil:
		return read.scanErr.Error()
	case waitErr != nil:
		return getFailureMessage(waitErr, stderr)
	case !read.isWritten && strings.TrimSpace(stderr) != "":
		return getFailureMessage(errNoOutput, stderr)
	}
	return ""
}

func (r *Runner) listTools(ctx context.Context) ([]*tools.ToolInfo, error) {
	if r.deps.Tools == nil {
		return nil, nil
	}
	listing, cancel := context.WithTimeout(ctx, listLimit)
	defer cancel()
	listed, err := r.deps.Tools.ListTools(listing)
	if err != nil {
		return nil, err
	}
	return listed.Tools, nil
}

func (r *Runner) serveTools(ctx context.Context, listed []*tools.ToolInfo, request *contract.TaskRequest, connectionID string, frames *turn) (ServedTools, error) {
	if len(listed) == 0 {
		return nil, nil
	}
	toolContext, vaultID := maps.Clone(request.GetToolContext()), request.GetVaultId()
	return r.deps.ToolServer.Serve(ctx, listed, func(ctx context.Context, name string, arguments []byte) (*tools.CallResponse, error) {
		frames.hasInvokedTool.Store(true)
		return r.deps.Tools.InvokeTool(ctx, tools.Call{Name: name, Arguments: arguments, Context: toolContext, VaultID: vaultID, ConnectionID: connectionID})
	})
}

// ForgetVault removes the session associations of the vault.
func (r *Runner) ForgetVault(ctx context.Context, vaultID string) error {
	r.sessions.forgetVault(vaultID)
	return r.deps.Bindings.ForgetVault(ctx, vaultID)
}

// Close ends every run, waits for it and refuses further runs. It returns the errors of ending the
// endpoints of the runs.
func (r *Runner) Close() error {
	return r.deps.Runs.Close()
}

func readFailure(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if _, isTryNext := connection.IsTryNext(err); isTryNext || connection.IsStop(err) {
		return err
	}
	return connection.NewStopError(connection.ReasonUnavailable)
}

func indexTools(listed []*tools.ToolInfo) map[string]*tools.ToolInfo {
	byName := make(map[string]*tools.ToolInfo, len(listed))
	for _, one := range listed {
		byName[one.GetName()] = one
	}
	return byName
}

func writePrompt(listed []*tools.ToolInfo, request *contract.TaskRequest) string {
	var sentences []string
	for _, one := range listed {
		for _, sentence := range one.GetInstructions() {
			if !slices.Contains(sentences, sentence) {
				sentences = append(sentences, sentence)
			}
		}
	}
	var texts []string
	if len(sentences) > 0 {
		texts = append(texts, strings.Join(sentences, " "))
	}
	for _, note := range request.GetContextNotes() {
		heading := "The note " + note.GetPath()
		if title := note.GetTitle(); title != "" {
			heading += " (" + title + ")"
		}
		texts = append(texts, heading+":\n\n"+note.GetText())
	}
	return strings.Join(append(texts, request.GetPrompt()), "\n\n")
}

// collector keeps the text of an answer.
type collector struct {
	text strings.Builder
}

func (c *collector) SendText(text string) error {
	c.text.WriteString(text)
	return nil
}

func (*collector) SendToolCall(string, string) error { return nil }
