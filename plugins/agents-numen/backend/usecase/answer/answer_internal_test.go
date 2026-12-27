package answer

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/domain/settings"
)

// staticSettings gives the settings it was made with.
type staticSettings struct{ value settings.Settings }

func (s staticSettings) Get() settings.Settings { return s.value }

type stubChat struct {
	stream func(ctx context.Context, turn conversation.Turn, emit func(string) error) (conversation.Reply, error)
}

func (s stubChat) Stream(ctx context.Context, turn conversation.Turn, emit func(string) error) (conversation.Reply, error) {
	return s.stream(ctx, turn, emit)
}

type stubModels struct {
	connections []conversation.ChatConnection
	err         error
}

func (s stubModels) ListConnections(context.Context) ([]conversation.ChatConnection, error) {
	return s.connections, s.err
}

func (s stubModels) ListModels(context.Context, conversation.ChatConnection) ([]conversation.ModelOption, error) {
	return nil, nil
}

type stubTools struct{}

func (stubTools) ListTools(context.Context) ([]conversation.Tool, error) { return nil, nil }

func (stubTools) CallTool(context.Context, string, string, conversation.Scope) conversation.ToolResult {
	return conversation.ToolResult{}
}

func TestReadChatReason(t *testing.T) {
	single := &connection.AllFailedError{
		Failures: []connection.Failure{{Code: connection.ReasonRateLimited}},
	}
	if got := readChatReason(single); got != connection.ReasonRateLimited {
		t.Errorf("single failure: got %v, want %v", got, connection.ReasonRateLimited)
	}
	if got := readChatReason(&connection.AllFailedError{}); got != connection.ReasonUnavailable {
		t.Errorf("empty failures: got %v, want %v", got, connection.ReasonUnavailable)
	}
	if got := readChatReason(errors.New("plain")); got != connection.ReasonUnavailable {
		t.Errorf("plain error: got %v, want %v", got, connection.ReasonUnavailable)
	}
}

func TestFindModelAndModelError(t *testing.T) {
	sentinel := errors.New("backend unreachable")
	a, err := New(Parts{
		Store: staticSettings{},
		Chat: stubChat{stream: func(context.Context, conversation.Turn, func(string) error) (conversation.Reply, error) {
			return conversation.Reply{}, nil
		}},
		Models: stubModels{err: sentinel},
		Tools:  stubTools{},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := a.findModel(t.Context(), "c1|m1"); !errors.Is(err, errConnections) || !errors.Is(err, sentinel) {
		t.Fatalf("findModel error = %v, want wrapped errConnections and sentinel", err)
	}

	a.models = stubModels{
		connections: []conversation.ChatConnection{{ID: "c1", Name: "One", ModelField: "model"}},
	}
	model, err := a.findModel(t.Context(), "c1|m1")
	if err != nil || model != (conversation.Model{ConnectionID: "c1", Field: "model", ID: "m1"}) {
		t.Fatalf("findModel index 0 = (%+v, %v), want c1/model/m1", model, err)
	}

	retryAfter, isTryNext := connection.IsTryNext(a.readModelError(t.Context(), errConnections, func(*acp.TaskFrame) error { return nil }))
	if !isTryNext || retryAfter != 0 {
		t.Errorf("readModelError try-next = (%v, %v), want (0, true)", retryAfter, isTryNext)
	}
}

func TestRunTaskSendErrNoConnectionIsNotNoModel(t *testing.T) {
	a, err := New(Parts{
		Store: staticSettings{},
		Chat: stubChat{stream: func(_ context.Context, _ conversation.Turn, emit func(string) error) (conversation.Reply, error) {
			return conversation.Reply{}, emit("hello")
		}},
		Models: stubModels{
			connections: []conversation.ChatConnection{{ID: "c1", Name: "One", ModelField: "model"}},
		},
		Tools: stubTools{},
	})
	if err != nil {
		t.Fatal(err)
	}

	sent := 0
	call := connection.Call{Options: map[string]string{llm.OptionModel: "c1|m1"}}
	_, err = a.RunTask(t.Context(), call, &acp.TaskRequest{Prompt: "hi"}, func(*acp.TaskFrame) error {
		sent++
		return connection.ErrNoConnection
	})
	if !errors.Is(err, connection.ErrNoConnection) {
		t.Fatalf("err = %v, want ErrNoConnection", err)
	}
	if sent != 1 {
		t.Errorf("sent = %d, want 1 (must not send NoModelText)", sent)
	}
}
