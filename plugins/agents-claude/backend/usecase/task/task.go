// Package task runs the Claude Code program: a prompt turn of acp.task, with the tools of the host
// served to the program, and a single answer with no tool for llm.complete.
package task

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/arguments"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/domain/environment"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/model"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/stream"
)

// listLimit is how long the host has to list the tools of a task.
const listLimit = 10 * time.Second

var (
	errNotInstalled  = errors.New("claude code is not installed")
	errEmptyResponse = errors.New("the program ended the answer with no text")
)

// Settings gives the settings in force.
type Settings interface {
	Get() settings.Values
}

// Dependencies are what a Runner needs. Without Tools, a task is served no tool.
type Dependencies struct {
	Bindings    *contract.SessionStore
	Settings    Settings
	Finder      ports.ProgramFinder
	Reasoning   Reasoning
	Launcher    ports.Launcher
	ToolConfig  ports.ToolConfig
	Environment ports.Environment
	Tools       Tools
	ToolServer  ToolServer
	Arguments   Arguments
	Runs        Runs
	Sessions    ports.Sessions
}

// Runner starts the program for each task and answer, and keeps the session of each conversation.
type Runner struct {
	deps Dependencies
}

// New creates a Runner, and refuses dependencies that are missing.
func New(deps Dependencies) (*Runner, error) {
	if deps.Settings == nil || deps.Finder == nil || deps.Reasoning == nil || deps.Launcher == nil ||
		deps.ToolConfig == nil || deps.Environment == nil || deps.ToolServer == nil || deps.Arguments == nil || deps.Runs == nil || deps.Sessions == nil {
		return nil, errors.New("task: every dependency but the tools is required")
	}
	return &Runner{deps: deps}, nil
}

var _ contract.Runner = (*Runner)(nil)

// FindProgram returns the command of the program: the executable path of the settings when it is
// runnable, else the program found on the machine, else none.
func (r *Runner) FindProgram() string {
	return r.deps.Finder.Find(r.deps.Settings.Get().ExecutablePath)
}

// GetEnvironment returns the variables the program is started with.
func (r *Runner) GetEnvironment() []string {
	return environment.DropSession(r.deps.Environment.GetVariables())
}

// RunTask runs the program on one prompt turn and sends what it reports as frames. The program may
// call the tools of the host the plugin lists, and the web search of its own; the turns of one
// conversation of one connection continue one session of the program. A program that is not installed
// is a failure to try the next connection after. A run that fails sends what the program said of the
// failure as a message of its own and stops; a run that reached its limit of turns ends with that
// reason. A canceled task returns the error of ctx.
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
	tooling, err := r.serveTools(runCtx, listed, request, call.ConnectionID, frames)
	if err != nil {
		return nil, readFailure(ctx, connection.NewStopError(connection.ReasonUnavailable))
	}
	served, configFile, servers := tooling.served, tooling.configFile, tooling.servers
	defer r.releaseTools(ctx, served, configFile)

	values := r.deps.Settings.Get()
	modelName, level := r.chooseModel(call)
	binding, err := r.deps.Bindings.Begin(runCtx, request, call, program, modelName)
	if err != nil {
		return nil, err
	}
	key, session := "", binding.GetSessionID()
	if request.GetSavedTurn() == nil && request.GetConversation() != "" {
		key = strconv.Quote(request.GetVaultId()) + strconv.Quote(request.GetConversation()) + strconv.Quote(call.ConnectionID) + strconv.Quote(program) + strconv.Quote(modelName)
		session = r.deps.Sessions.Get(key)
		r.deps.Sessions.Set(key, "")
	}
	var sessionID string
	defer func() { r.deps.Runs.KeepError(binding.Finish(runCtx, sessionID)) }()
	options := arguments.Options{
		Instructions: writeInstructions(listed), Model: modelName, Reasoning: level, Configuration: configFile,
		Session: session, Turns: 0, Tools: listNames(listed), Servers: servers, MayReadHooks: values.MayReadHooks,
	}
	done, err := r.runSession(runCtx, program, options, request, frames)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil && done.GetStopReason() == contract.StopReason_STOP_REASON_END_TURN {
		sessionID = frames.session
		r.deps.Sessions.Set(key, sessionID)
	}
	return done, err
}

func (r *Runner) runSession(ctx context.Context, program string, options arguments.Options, request *contract.TaskRequest, frames *turn) (*contract.TaskDone, error) {
	prompt := writePrompt(request)
	if options.Session == "" {
		prompt = writeHistoryPrompt(request, prompt)
	}
	streamOptions := stream.Options{
		Record: func(id string) { frames.session = id }, ExpectsVault: options.Configuration != "",
	}
	reason, err := r.runProgram(ctx, program, arguments.Build(options), prompt, frames, streamOptions)
	if err == nil && isSessionMissing(ctx, options.Session, reason, frames) {
		options.Session = ""
		reason, err = r.runProgram(ctx, program, arguments.Build(options), writeHistoryPrompt(request, prompt), frames, streamOptions)
	}
	if frames.sendErr != nil {
		return nil, frames.sendErr
	}
	if ctx.Err() != nil {
		return nil, connection.NewStopError(connection.ReasonUnavailable)
	}
	if err != nil {
		if frames.hasInvokedTool.Load() || frames.isSent {
			return nil, connection.NewStopError(connection.ReasonUnavailable)
		}
		return nil, readFailure(ctx, err)
	}
	return endTurn(frames, reason)
}

func isSessionMissing(ctx context.Context, session, reason string, frames *turn) bool {
	return session != "" && reason == "No conversation found with session ID: "+session &&
		ctx.Err() == nil && frames.session == "" && !frames.isSent && !frames.hasInvokedTool.Load()
}

func writeHistoryPrompt(request *contract.TaskRequest, prompt string) string {
	if history := contract.GetHistoryPrompt(request); history != "" {
		return history + "\n" + prompt
	}
	return prompt
}

func endTurn(frames *turn, reason string) (*contract.TaskDone, error) {
	switch reason {
	case "":
		return &contract.TaskDone{StopReason: contract.StopReason_STOP_REASON_END_TURN}, nil
	case stream.ReasonMaxTurns:
		return &contract.TaskDone{StopReason: contract.StopReason_STOP_REASON_MAX_TURN_REQUESTS}, nil
	}
	if err := frames.SendMessage(reason); err != nil {
		return nil, err
	}
	return nil, connection.NewStopError(connection.ReasonUnavailable)
}

func (r *Runner) releaseTools(ctx context.Context, served ServedTools, configFile string) {
	var err error
	if served != nil {
		err = served.Close(context.WithoutCancel(ctx))
	}
	r.deps.Runs.KeepError(errors.Join(err, r.deps.ToolConfig.Remove(configFile)))
}

// Answer runs the program once on the prompt, with the instructions as the system prompt, no tool and
// one turn, and returns the text of its answer. A run that fails returns what the program said of it. A run
// cut off by Close or by the cancellation of ctx returns the error of the run context and no text.
func (r *Runner) Answer(ctx context.Context, call connection.Call, instructions, prompt string) (string, error) {
	program := r.FindProgram()
	if program == "" {
		return "", errNotInstalled
	}
	runCtx, end, err := r.deps.Runs.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer end()
	modelName, level := r.chooseModel(call)
	args := arguments.Build(arguments.Options{
		Instructions: instructions, Model: modelName, Reasoning: level, Configuration: "",
		Session: "", Turns: 0, Tools: nil, Servers: nil, MayReadHooks: false,
	})
	answer := &collector{text: strings.Builder{}}
	reason, err := r.runProgram(runCtx, program, args, prompt, answer, stream.Options{Record: nil, ExpectsVault: false})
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

func (r *Runner) chooseModel(call connection.Call) (string, string) {
	modelName := call.Options[llm.OptionModel]
	level := r.deps.Reasoning.GetReasoning(modelName, call.Options[llm.OptionReasoning])
	if modelName == model.DefaultName {
		modelName = ""
	}
	return modelName, level
}

func (r *Runner) runProgram(
	ctx context.Context, program string, args []string, input string, sink stream.Sink, opts stream.Options,
) (string, error) {
	dir, err := r.deps.Runs.GetDir()
	if err != nil {
		return "", err
	}
	proc, err := r.deps.Launcher.Launch(ctx, ports.Launch{
		Command: program, Args: args, Dir: dir, Env: r.GetEnvironment(), Input: input,
	})
	if err != nil {
		return "", connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	type parsed struct {
		reason string
		err    error
	}
	results := make(chan parsed, 1)
	go func() {
		reason, err := stream.Parse(ctx, proc.Output(), sink, opts)
		results <- parsed{reason: reason, err: err}
	}()
	var result parsed
	var closeErr error
	select {
	case result = <-results:
		closeErr = proc.Output().Close()
	case <-ctx.Done():
		closeErr = proc.Output().Close()
		result = <-results
	}
	waitErr := errors.Join(closeErr, proc.Wait())
	if result.err != nil {
		return "", result.err
	}
	select {
	case <-ctx.Done():
		return "", nil
	default:
	}
	switch {
	case result.reason != "":
		return result.reason, nil
	case waitErr != nil:
		return getFailureMessage(waitErr, proc.Stderr()), nil
	}
	return "", nil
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

// toolAccess is how a run reaches its tools: the server, the file that tells the program where it is and the names of
// its servers.
type toolAccess struct {
	served     ServedTools
	configFile string
	servers    []string
}

func (r *Runner) serveTools(
	ctx context.Context, listed []*tools.ToolInfo, request *contract.TaskRequest, connectionID string, frames *turn,
) (toolAccess, error) {
	if len(listed) == 0 {
		return toolAccess{}, nil
	}
	toolContext, vaultID := maps.Clone(request.GetToolContext()), request.GetVaultId()
	served, err := r.deps.ToolServer.Serve(ctx, listed, func(ctx context.Context, name string, arguments []byte) (*tools.CallResponse, error) {
		frames.hasInvokedTool.Store(true)
		return r.deps.Tools.InvokeTool(ctx, tools.Call{Name: name, Arguments: arguments, Context: toolContext, VaultID: vaultID, ConnectionID: connectionID})
	})
	if err != nil {
		return toolAccess{}, err
	}
	configFile, servers, err := r.deps.ToolConfig.Write(served.GetURL(), served.GetToken())
	if err != nil {
		return toolAccess{}, errors.Join(err, served.Close(context.WithoutCancel(ctx)))
	}
	return toolAccess{served: served, configFile: configFile, servers: servers}, nil
}

// ForgetVault removes the session associations of the vault.
func (r *Runner) ForgetVault(ctx context.Context, vaultID string) error {
	r.deps.Sessions.ForgetVault(vaultID)
	return r.deps.Bindings.ForgetVault(ctx, vaultID)
}

// Close ends every run, waits for it, refuses further runs and removes the folder of the runs. It returns
// the errors of releasing the tools of the runs as well.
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

func listNames(listed []*tools.ToolInfo) []string {
	names := make([]string, 0, len(listed))
	for _, one := range listed {
		names = append(names, one.GetName())
	}
	slices.Sort(names)
	return names
}

func writeInstructions(listed []*tools.ToolInfo) string {
	var sentences []string
	for _, one := range listed {
		for _, sentence := range one.GetInstructions() {
			if !slices.Contains(sentences, sentence) {
				sentences = append(sentences, sentence)
			}
		}
	}
	return strings.Join(sentences, " ")
}

func writePrompt(request *contract.TaskRequest) string {
	texts := make([]string, 0, len(request.GetContextNotes())+1)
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

func (*collector) SendToolCall(string, string, string) error { return nil }

func (*collector) SendThought(string) error { return nil }

func (*collector) SendToolInput(string, string, string) error { return nil }

func (*collector) SendToolResult(string, bool) error { return nil }
