// Package task carries out acp.task: a prompt turn of the agent program a connection names, in the
// session of its conversation, with the tools of the host served to the program.
package task

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/agents"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/ports"
)

const (
	fieldProgram = "program"
	// defaultOpenLimit is how long a program has to open a session where the settings give no limit.
	defaultOpenLimit = 120 * time.Second
	// listLimit is how long the host has to list the tools when a session opens.
	listLimit = 10 * time.Second
)

// Dependencies are what a Runner needs. Without Tools, a session is served no tool; without Log, a session
// writes no warning.
type Dependencies struct {
	Sessions   ports.Sessions
	Bindings   *contract.SessionStore
	LookPath   func(program string) (string, error)
	Tools      Tools
	ToolServer ToolServer
	Arguments  Arguments
	Clock      Clock
	Settings   Settings
	Log        acp.Log
}

// Runner carries out the tasks of the connections and keeps the sessions of their conversations.
type Runner struct {
	sessions   ports.Sessions
	bindings   *contract.SessionStore
	lookPath   func(program string) (string, error)
	tools      Tools
	toolServer ToolServer
	arguments  Arguments
	settings   Settings
	log        acp.Log
	pool       *pool[*conversation]
}

// New creates a Runner, and refuses dependencies that are missing.
func New(deps Dependencies) (*Runner, error) {
	if deps.Sessions == nil || deps.ToolServer == nil || deps.Arguments == nil || deps.Clock == nil || deps.Settings == nil {
		return nil, errors.New("task: a session opener, a tool server, an arguments reader, a clock and the settings are required")
	}
	return &Runner{
		sessions: deps.Sessions, bindings: deps.Bindings,
		lookPath: deps.LookPath, tools: deps.Tools, toolServer: deps.ToolServer, arguments: deps.Arguments,
		settings: deps.Settings, log: deps.Log, pool: newPool[*conversation](deps.Clock),
	}, nil
}

var _ contract.Runner = (*Runner)(nil)

// RunTask carries out one prompt turn in the session of the conversation of the request, opened for the
// turn where the plugin keeps none, and sends the session updates of the turn as frames. A program that
// cannot be found or does not open a session is a failure to try the next connection after; a turn that
// fails is a stop. A canceled turn is canceled in the program too, and the cancellation of ctx is the
// error of a task that could not run.
func (r *Runner) RunTask(
	ctx context.Context, call connection.Call, request *contract.TaskRequest, send func(*contract.TaskFrame) error,
) (*contract.TaskDone, error) {
	agent, err := agents.Find(call.Type, call.Fields[fieldProgram], r.lookPath)
	if errors.Is(err, agents.ErrNoProgram) {
		return nil, connection.NewStopError(connection.ReasonInvalidRequest)
	}
	if err != nil {
		return nil, connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	binding, err := r.bindings.Begin(ctx, request, call, agent.GetKey(), call.Options[llm.OptionModel])
	if err != nil {
		return nil, err
	}
	sessionID := ""
	defer func() {
		r.pool.keepError(binding.Finish(ctx, sessionID))
	}()
	current, err := r.acquire(ctx, request, call, agent, binding.GetSessionID())
	if err != nil {
		return nil, readFailure(ctx, err)
	}
	if current.isNew {
		if err := r.open(ctx, current.entry.value, agent, binding.GetSessionID(), call.Options[llm.OptionModel]); err != nil {
			r.pool.release(ctx, current.entry, current.isKept, true)
			return nil, readFailure(ctx, err)
		}
	}
	done, isBroken, err := r.runTurn(ctx, current.entry.value, call, request, send)
	if err == nil && done.GetStopReason() == contract.StopReason_STOP_REASON_END_TURN {
		sessionID, _ = getReference(current.entry.value.session)
	}
	r.pool.release(ctx, current.entry, current.isKept, isBroken)
	return done, err
}

func (r *Runner) acquire(ctx context.Context, request *contract.TaskRequest, call connection.Call, agent agents.Agent, sessionID string) (lease[*conversation], error) {
	key := getSessionKey(request, call, agent)
	current, err := r.pool.acquire(ctx, key, newConversation)
	if err != nil || current.isNew || request.GetSavedTurn() == nil {
		return current, err
	}
	id, _ := getReference(current.entry.value.session)
	if sessionID != "" && sessionID == id {
		return current, nil
	}
	r.pool.release(ctx, current.entry, current.isKept, true)
	return r.pool.acquire(ctx, key, newConversation)
}

func getReference(session ports.Session) (string, bool) {
	if reference, ok := session.(ports.SessionReference); ok {
		return reference.GetReference()
	}
	return "", false
}

func getSessionKey(request *contract.TaskRequest, call connection.Call, agent agents.Agent) string {
	if request.GetConversation() == "" {
		return ""
	}
	return strconv.Quote(request.GetVaultId()) + strconv.Quote(request.GetConversation()) +
		strconv.Quote(call.ConnectionID) + strconv.Quote(agent.GetKey()) +
		strconv.Quote(call.Options[llm.OptionModel]) + strconv.FormatBool(request.GetSavedTurn() != nil)
}

func (r *Runner) runTurn(
	ctx context.Context, conv *conversation, call connection.Call, request *contract.TaskRequest, send func(*contract.TaskFrame) error,
) (*contract.TaskDone, bool, error) {
	conv.setScope(request.GetToolContext(), request.GetVaultId(), call.ConnectionID)
	session := conv.session
	if err := session.SetModel(ctx, call.Options[llm.OptionModel]); err != nil {
		return nil, true, readFailure(ctx, err)
	}
	if err := session.SetReasoning(ctx, call.Options[llm.OptionReasoning]); err != nil {
		return nil, true, readFailure(ctx, err)
	}
	reason, err := session.Prompt(ctx, conv.writePrompt(request), newTurn(conv.listed, r.arguments, send))
	conv.isPrompted = true
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, true, ctxErr
	}
	if failed, isSendError := errors.AsType[*sendError](err); isSendError {
		return nil, true, failed.err
	}
	if err != nil {
		return nil, true, connection.NewStopError(connection.ReasonUnavailable)
	}
	return &contract.TaskDone{StopReason: writeStopReason(reason)}, reason != acp.StopEndTurn, nil
}

func (r *Runner) open(ctx context.Context, conv *conversation, agent agents.Agent, sessionID, model string) error {
	if r.tools != nil {
		listing, cancel := context.WithTimeout(ctx, listLimit)
		listed, err := r.tools.ListTools(listing)
		cancel()
		if err != nil {
			return connection.NewStopError(connection.ReasonUnavailable)
		}
		conv.setTools(listed.Tools)
	}
	var served ServedTools
	var servers []acp.Server
	if len(conv.listed) > 0 {
		var err error
		served, err = r.toolServer.Serve(ctx, listTools(conv), conv.invokeWith(r.tools))
		if err != nil {
			return connection.NewStopError(connection.ReasonUnavailable)
		}
		servers = []acp.Server{{Name: acp.ServerName, URL: served.GetURL(), Token: served.GetToken()}}
	}
	opening, cancel := context.WithTimeout(ctx, r.getOpenLimit())
	defer cancel()
	session, err := r.sessions.OpenSession(opening, acp.Start{
		Command: agent.Command, Servers: servers, Log: r.log, ResumeID: sessionID, ResumeModel: model,
	})
	if err != nil {
		failure := connection.NewTryNextError(connection.ReasonUnavailable, 0)
		if sessionID != "" {
			failure = connection.NewStopError(connection.ReasonUnavailable)
		}
		return errors.Join(failure, closeServedTools(ctx, served))
	}
	_, conv.isPrompted = getReference(session)
	return conv.setSession(ctx, session, served)
}

func listTools(conv *conversation) []*tools.ToolInfo {
	listed := make([]*tools.ToolInfo, 0, len(conv.listed))
	for _, name := range conv.listNames() {
		listed = append(listed, conv.listed[name])
	}
	return listed
}

func readFailure(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if _, isTryNext := connection.IsTryNext(err); isTryNext || connection.IsStop(err) {
		return err
	}
	if errors.Is(err, errClosed) {
		return connection.NewStopError(connection.ReasonUnavailable)
	}
	return connection.NewTryNextError(connection.ReasonUnavailable, 0)
}

func (r *Runner) getOpenLimit() time.Duration {
	if limit := r.settings.RequestTimeout(); limit > 0 {
		return limit
	}
	return defaultOpenLimit
}

// ForgetVault ends the conversations of the vault and invalidates their saved bindings.
func (r *Runner) ForgetVault(ctx context.Context, vaultID string) error {
	return errors.Join(r.bindings.ForgetVault(ctx, vaultID), r.pool.forget(ctx, strconv.Quote(vaultID)))
}

// CloseIdle closes the sessions that have gone unused for 30 minutes, and returns the errors of closing
// sessions since the last call.
func (r *Runner) CloseIdle(ctx context.Context) error {
	return r.pool.closeIdleConversations(ctx)
}

// Close closes every session, and ends a task that still runs.
func (r *Runner) Close(ctx context.Context) error {
	return r.pool.close(ctx)
}
