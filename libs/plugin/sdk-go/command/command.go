// Package command lets a plugin run the commands its manifest declares and its handlers of the shared
// commands. A Handler runs them; Mount serves one to the host as PluginCommandService.
//
// The host checks every call against the manifest before it is passed to a Handler: the command is
// declared, its when condition holds over the file, every required argument is given, and every
// argument is declared and holds a value of its type.
package command

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

var (
	// ErrUnknownCommand is a command the handler does not run.
	ErrUnknownCommand = errors.New("no command of that id")
	// ErrBadArguments is a call whose arguments the command cannot run with. A handler wraps it with
	// what is wrong.
	ErrBadArguments = errors.New("the arguments do not fit the command")
	// ErrUnavailable is a command the plugin cannot start now, such as one whose model is not there. A handler wraps
	// it with what is missing. For a shared command the person picked no handler of, the host then runs the handler of
	// another plugin.
	ErrUnavailable = errors.New("the command cannot start now")
	// ErrDuplicate is a second command added under an id.
	ErrDuplicate = errors.New("a command of that id is already added")
)

// The keys of the application for a command that failed with no sentence of its own.
const (
	keyFailed      = "command.failed"
	keyUnavailable = "command.failed.unavailable"
)

// ArgumentVersion is the argument the host gives a command whose manifest declares a condition on
// the text versions of a file: the id of the version that meets it.
const ArgumentVersion = "version-id"

// Arguments are the values of a call's arguments by their declared names, each as text: a number in
// decimal, a boolean as true or false. An optional argument left out is absent.
type Arguments map[string]string

// GetString returns the argument, empty where it was not given.
func (a Arguments) GetString(name string) string {
	return a[name]
}

// Request is one run of a command.
//
//numen:api
type Request struct {
	// Command is the id the manifest declares the command under.
	Command string
	// Path is the file the command runs over, relative to the vault folder. Empty for a run with no
	// target, such as one from the palette.
	Path string
	// Paths are the notes a trigger on note.frontmatterChanged runs the command over in one call; Path
	// is empty then. Empty for any other run.
	Paths     []string
	Arguments Arguments
	// ItemID is the id of the item a person picked, for a command that offers its own items. Empty for
	// a run without a pick, such as one from numen or a trigger.
	ItemID string
}

// Result is what a command that ran answers.
//
//numen:api
type Result struct {
	// Message is the outcome text shown to the user, or its key in the locale files of the plugin.
	Message string
	// Params are the values of the parameters of Message.
	Params map[string]string
	// OpenedPath is the file a window opens once the command ran, relative to the vault folder. Empty
	// for a command that leaves nothing to open.
	OpenedPath string
}

// FailedError is a command that failed for a reason a person can act on.
//
//numen:api
type FailedError struct {
	// Message is the key of the sentence shown to the user in the locale files of the plugin.
	Message string
	// Params are the values of the parameters of Message.
	Params map[string]string
	// Err is the technical error, which is written to the log; nil for none. One that wraps ErrUnavailable makes the
	// failure a command the plugin cannot start now.
	Err error
}

// Error returns the message with the technical error after it.
func (e *FailedError) Error() string {
	if e.Err == nil {
		return e.Message
	}
	return e.Message + ": " + e.Err.Error()
}

// Unwrap returns the technical error.
func (e *FailedError) Unwrap() error { return e.Err }

// Handler runs the commands a plugin declares. On failure it returns ErrUnknownCommand for a command it does not run,
// ErrBadArguments for arguments it cannot run with, ErrUnavailable for a command it cannot start now and a *FailedError
// with the sentence a person reads. An error without a sentence is written to the log, and the person reads only that the
// command failed or is not available.
type Handler interface {
	RunCommand(ctx context.Context, request Request) (Result, error)
}

// Run is a function that runs one command.
type Run func(ctx context.Context, request Request) (Result, error)

// Registry is a Handler of the commands added to it by id.
type Registry struct {
	mu       sync.RWMutex
	commands map[string]registeredCommand
}

func New() *Registry {
	return &Registry{commands: map[string]registeredCommand{}}
}

func (r *Registry) Add(id string, run Run) error {
	return r.AddWithItems(id, run, nil)
}

// AddWithItems registers a command and its item list over a file.
func (r *Registry) AddWithItems(id string, run Run, list ListItems) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, isAdded := r.commands[id]; isAdded {
		return fmt.Errorf("%w: %s", ErrDuplicate, id)
	}
	r.commands[id] = registeredCommand{run: run, list: list}
	return nil
}

// RunCommand runs the command added under the request's id.
func (r *Registry) RunCommand(ctx context.Context, request Request) (Result, error) {
	r.mu.RLock()
	command, isAdded := r.commands[request.Command]
	r.mu.RUnlock()
	if !isAdded {
		return Result{}, fmt.Errorf("%w: %s", ErrUnknownCommand, request.Command)
	}
	return command.run(ctx, request)
}

// Mount registers the handler as PluginCommandService on s.
func Mount(s *server.Server, handler Handler) {
	s.RegisterAuthenticated(numenv1connect.NewPluginCommandServiceHandler(service{handler: handler}))
}

// service answers PluginCommandService with a Handler.
type service struct {
	numenv1connect.UnimplementedPluginCommandServiceHandler

	handler Handler
}

// RunCommand runs the command and returns the handler's result. A failure is returned as an error code with a message.
func (s service) RunCommand(
	ctx context.Context, req *connect.Request[v1.RunCommandRequest],
) (*connect.Response[v1.RunCommandResponse], error) {
	result, err := s.handler.RunCommand(ctx, readRequest(req.Msg))
	if err == nil {
		return connect.NewResponse(writeResult(result)), nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	return connect.NewResponse(writeFailure(req.Msg.GetCommand(), err)), nil
}

func readRequest(msg *v1.RunCommandRequest) Request {
	return Request{
		Command:   msg.GetCommand(),
		Path:      msg.GetPath(),
		Paths:     msg.GetPaths(),
		Arguments: Arguments(msg.GetArguments()),
		ItemID:    msg.GetItemId(),
	}
}

func writeResult(result Result) *v1.RunCommandResponse {
	return &v1.RunCommandResponse{Message: result.Message, Params: result.Params, OpenedPath: result.OpenedPath}
}

func writeFailure(command string, err error) *v1.RunCommandResponse {
	code := getErrorCode(err)
	message, params := describeFailure(command, code, err)
	return &v1.RunCommandResponse{Error: code, Message: message, Params: params}
}

func describeFailure(command string, code v1.ErrorCode, err error) (message string, params map[string]string) {
	if code == v1.ErrorCode_ERROR_CODE_NOT_FOUND || code == v1.ErrorCode_ERROR_CODE_INVALID {
		return err.Error(), nil
	}
	slog.Error("run the command", "command", command, "error", err)
	if failed, isFailed := errors.AsType[*FailedError](err); isFailed {
		return failed.Message, failed.Params
	}
	if code == v1.ErrorCode_ERROR_CODE_UNAVAILABLE {
		return keyUnavailable, nil
	}
	return keyFailed, nil
}

func getErrorCode(err error) v1.ErrorCode {
	switch {
	case errors.Is(err, ErrUnknownCommand):
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND
	case errors.Is(err, ErrBadArguments):
		return v1.ErrorCode_ERROR_CODE_INVALID
	case errors.Is(err, ErrUnavailable):
		return v1.ErrorCode_ERROR_CODE_UNAVAILABLE
	default:
		return v1.ErrorCode_ERROR_CODE_INTERNAL
	}
}
