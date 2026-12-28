package command

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http/httptest"
	"slices"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func newRegistry(t *testing.T) *Registry {
	t.Helper()
	registry := New()
	err := registry.Add("greet", func(_ context.Context, request Request) (Result, error) {
		if request.Arguments.GetString("times") == "-1" {
			return Result{}, fmt.Errorf("%w: times cannot be negative", ErrBadArguments)
		}
		if request.Arguments.GetString("loud") == "true" {
			return Result{Message: "HELLO " + request.Arguments.GetString("name"), OpenedPath: request.Path}, nil
		}
		return Result{Message: "hello " + request.Arguments.GetString("name")}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Add("fail", func(context.Context, Request) (Result, error) {
		return Result{}, errors.New("the disk is full")
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Add("wait", func(context.Context, Request) (Result, error) {
		return Result{}, fmt.Errorf("%w: the model is not there", ErrUnavailable)
	}); err != nil {
		t.Fatal(err)
	}
	return registry
}

func run(t *testing.T, handler Handler, request *v1.RunCommandRequest) *v1.RunCommandResponse {
	t.Helper()
	res, err := service{handler: handler}.RunCommand(t.Context(), connect.NewRequest(request))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg
}

func TestCommand_RunsWithFileAndArgumentsAndReturnsOutput(t *testing.T) {
	res := run(t, newRegistry(t), &v1.RunCommandRequest{
		Command: "greet", Path: "a.md", Arguments: map[string]string{"name": "Ann", "loud": "true"},
	})

	if res.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || res.GetMessage() != "HELLO Ann" || res.GetOpenedPath() != "a.md" {
		t.Errorf("the command answered %v", res)
	}
}

func TestCommand_FailureReturnsCodeAndMessage(t *testing.T) {
	cases := map[string]struct {
		request *v1.RunCommandRequest
		want    v1.ErrorCode
		message string
	}{
		"a command not added": {
			&v1.RunCommandRequest{Command: "shred"}, v1.ErrorCode_ERROR_CODE_NOT_FOUND,
			"no command of that id: shred",
		},
		"arguments it cannot run with": {
			&v1.RunCommandRequest{Command: "greet", Arguments: map[string]string{"times": "-1"}},
			v1.ErrorCode_ERROR_CODE_INVALID,
			"the arguments do not fit the command: times cannot be negative",
		},
		"a command that cannot start": {
			&v1.RunCommandRequest{Command: "wait"}, v1.ErrorCode_ERROR_CODE_UNAVAILABLE,
			"the command cannot start now: the model is not there",
		},
		"a failure": {
			&v1.RunCommandRequest{Command: "fail"}, v1.ErrorCode_ERROR_CODE_INTERNAL, "the disk is full",
		},
	}
	for name, one := range cases {
		t.Run(name, func(t *testing.T) {
			res := run(t, newRegistry(t), one.request)

			if res.GetError() != one.want || res.GetMessage() != one.message {
				t.Errorf("the command answered %v, want %v %q", res, one.want, one.message)
			}
		})
	}
}

func TestCommand_SendsTheParamsOfItsMessage(t *testing.T) {
	registry := New()
	if err := registry.Add("beds.water", func(context.Context, Request) (Result, error) {
		return Result{Message: "beds.watered", Params: map[string]string{"bed": "Roses"}, OpenedPath: "Roses.md"}, nil
	}); err != nil {
		t.Fatal(err)
	}

	res := run(t, registry, &v1.RunCommandRequest{Command: "beds.water"})

	if res.GetMessage() != "beds.watered" || !maps.Equal(res.GetParams(), map[string]string{"bed": "Roses"}) || res.GetOpenedPath() != "Roses.md" {
		t.Errorf("the command answered %v, want the key beds.watered with the bed", res)
	}
}

func TestCommand_SendsTheKeyAndTheParamsOfAFailure(t *testing.T) {
	for cause, code := range map[error]v1.ErrorCode{
		errors.New("open valve: permission denied"): v1.ErrorCode_ERROR_CODE_INTERNAL,
		ErrUnavailable: v1.ErrorCode_ERROR_CODE_UNAVAILABLE,
	} {
		failure := &FailedError{Message: "beds.locked", Params: map[string]string{"bed": "Roses"}, Err: cause}
		registry := New()
		if err := registry.Add("beds.water", func(context.Context, Request) (Result, error) {
			return Result{}, fmt.Errorf("water the bed: %w", failure)
		}); err != nil {
			t.Fatal(err)
		}

		res := run(t, registry, &v1.RunCommandRequest{Command: "beds.water"})

		if res.GetError() != code || res.GetMessage() != "beds.locked" ||
			!maps.Equal(res.GetParams(), map[string]string{"bed": "Roses"}) {
			t.Errorf("the command answered %v, want %v and the key beds.locked with the bed", res, code)
		}
		if !errors.Is(failure, cause) {
			t.Errorf("%v does not hold its cause %v", failure, cause)
		}
	}
}

func TestAddRejectsDuplicateID(t *testing.T) {
	registry := newRegistry(t)

	err := registry.Add("greet", func(context.Context, Request) (Result, error) { return Result{}, nil })

	if !errors.Is(err, ErrDuplicate) {
		t.Errorf("a second command under the id is %v, want ErrDuplicate", err)
	}
}

func TestMountAndCanceledContextAndUnlockAfterRun(t *testing.T) {
	registry := newRegistry(t)
	h, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": "tok"}, func(s *server.Server) error {
		Mount(s, registry)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	client := numenv1connect.NewPluginCommandServiceClient(srv.Client(), srv.URL, connect.WithInterceptors(transport.NewBearer("tok")))
	res, err := client.RunCommand(t.Context(), connect.NewRequest(&v1.RunCommandRequest{
		Command:   "greet",
		Arguments: map[string]string{"name": "Bob"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetMessage() != "hello Bob" {
		t.Fatalf("got %q, want %q", res.Msg.GetMessage(), "hello Bob")
	}

	if err := registry.Add("extra", func(context.Context, Request) (Result, error) { return Result{Message: "ok"}, nil }); err != nil {
		t.Fatal(err)
	}

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = service{handler: registry}.RunCommand(canceledCtx, connect.NewRequest(&v1.RunCommandRequest{Command: "fail"}))
	if connect.CodeOf(err) != connect.CodeCanceled {
		t.Fatalf("got %v, want CodeCanceled", err)
	}
}

func TestCommand_PassesTheItemPickedToTheRun(t *testing.T) {
	registry := New()
	var got Request
	if err := registry.Add("download", func(_ context.Context, request Request) (Result, error) {
		got = request
		return Result{}, nil
	}); err != nil {
		t.Fatal(err)
	}

	run(t, registry, &v1.RunCommandRequest{Command: "download", Path: "talk.md", ItemId: "audio"})

	if got.ItemID != "audio" || got.Path != "talk.md" {
		t.Errorf("the run received %+v", got)
	}
}

func TestCommand_PassesThePathsOfATriggerToTheRun(t *testing.T) {
	registry := New()
	var got Request
	if err := registry.Add("tags.update", func(_ context.Context, request Request) (Result, error) {
		got = request
		return Result{}, nil
	}); err != nil {
		t.Fatal(err)
	}

	run(t, registry, &v1.RunCommandRequest{Command: "tags.update", Paths: []string{"a.md", "b.md"}})

	if !slices.Equal(got.Paths, []string{"a.md", "b.md"}) || got.Path != "" {
		t.Errorf("the run received %+v", got)
	}
}
