package answer

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/internal/adapter/transcriptfile"
)

// staticSettings gives the settings it was made with.
type staticSettings struct{ value settings.Settings }

func (s staticSettings) Get() settings.Settings { return s.value }

func TestRestoreCompleteTurnsWithinBudget(t *testing.T) {
	history := []conversation.Message{
		{Role: "user", Text: "first"},
		{Role: "assistant", Text: "old reply"},
		{Role: "user", Text: "second"},
		{Role: "assistant", Text: "recent reply"},
	}
	question := conversation.Message{Role: "user", Text: "continue"}
	budget := historyBudget - measureMessages(history[2:]) - measureMessages([]conversation.Message{question})
	instructions := string(make([]byte, budget-len("system")))
	messages := getMessages(history, question.Text, "", []conversation.Tool{{Instructions: []string{instructions}}})
	if len(messages) != 4 || messages[0].Role != "system" ||
		messages[1].Role != "user" || messages[1].Text != "second" ||
		messages[2].Role != "assistant" || messages[2].Text != "recent reply" ||
		messages[3].Role != "user" || messages[3].Text != question.Text {
		t.Fatalf("unexpected restored messages, count = %d", len(messages))
	}
}

func TestRunningCancelsRemainingTasksOnClose(t *testing.T) {
	r := &runningTasks{cancels: map[*context.CancelFunc]conversation.TranscriptKey{}}

	var firstCanceled, secondCanceled, thirdCanceled bool
	var first context.CancelFunc = func() { firstCanceled = true }
	var second context.CancelFunc = func() { secondCanceled = true }
	var third context.CancelFunc = func() { thirdCanceled = true }

	if !r.add(&first, conversation.TranscriptKey{}) || !r.add(&second, conversation.TranscriptKey{}) || !r.add(&third, conversation.TranscriptKey{}) {
		t.Fatal("add rejected a task before close")
	}
	r.remove(&second)
	if len(r.cancels) != 2 {
		t.Fatalf("len(cancels) = %d, want 2", len(r.cancels))
	}

	r.close()

	if !firstCanceled || secondCanceled || !thirdCanceled {
		t.Errorf("canceled = (%v, %v, %v), want (true, false, true)", firstCanceled, secondCanceled, thirdCanceled)
	}
	if len(r.cancels) != 0 {
		t.Errorf("len(cancels) after close = %d, want 0", len(r.cancels))
	}
}

func TestHistoryIgnoresEmptyIDAndExpiresIdleOnAppend(t *testing.T) {
	fakeClock := new(clocktest.Fake)
	fakeClock.Set(time.Date(2026, 3, 14, 9, 0, 0, 0, time.UTC))
	h := newHistory(transcriptfile.New(noFolder, func(error) {}), fakeClock)

	if err := h.append(conversation.TranscriptKey{}, []conversation.Message{{Role: "user", Text: "ephemeral"}}); err != nil {
		t.Fatal(err)
	}
	if len(h.conversations) != 0 {
		t.Fatalf("len(conversations) = %d, want 0", len(h.conversations))
	}

	first := conversation.TranscriptKey{ChatID: "c1"}
	if err := h.append(first, []conversation.Message{{Role: "user", Text: "first"}}); err != nil {
		t.Fatal(err)
	}
	fakeClock.Advance(20 * time.Minute)
	if err := h.append(first, []conversation.Message{{Role: "assistant", Text: "second"}}); err != nil {
		t.Fatal(err)
	}
	fakeClock.Advance(20 * time.Minute)
	if got, err := h.get(first); err != nil || len(got) != 2 {
		t.Fatalf("len(get(c1)) = %d, want 2", len(got))
	}

	fakeClock.Advance(10 * time.Minute)
	if err := h.append(conversation.TranscriptKey{ChatID: "c2"}, []conversation.Message{{Role: "user", Text: "fresh"}}); err != nil {
		t.Fatal(err)
	}
	if _, isKept := h.conversations[first]; isKept {
		t.Error("expected idle c1 to be forgotten during append of c2")
	}
}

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
		Models:      stubModels{err: sentinel},
		Tools:       stubTools{},
		Transcripts: transcriptfile.New(noFolder, func(error) {}),
		Clock:       new(clocktest.Fake),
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
		Tools:       stubTools{},
		Transcripts: transcriptfile.New(noFolder, func(error) {}),
		Clock:       new(clocktest.Fake),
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

func TestRunPreservesMessagesOnErrors(t *testing.T) {
	initial := []conversation.Message{{Role: "user", Text: "hi"}}

	t.Run("canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		r := &run{
			chat: stubChat{stream: func(context.Context, conversation.Turn, func(string) error) (conversation.Reply, error) {
				return conversation.Reply{}, nil
			}},
			turns: 1,
			send:  func(*acp.TaskFrame) error { return nil },
		}
		msgsTurn, err := r.runTurn(ctx, initial, cutAnswer{messageID: "message-1"})
		msgs, reason, isDone := msgsTurn.messages, msgsTurn.reason, msgsTurn.isDone
		if !errors.Is(err, context.Canceled) || len(msgs) != 1 || reason != acp.StopReason_STOP_REASON_UNSPECIFIED || isDone {
			t.Errorf("got (%v, %v, %v, %v)", msgs, reason, isDone, err)
		}
	})

	t.Run("emit error", func(t *testing.T) {
		emitErr := errors.New("send broke")
		r := &run{
			chat: stubChat{stream: func(_ context.Context, _ conversation.Turn, emit func(string) error) (conversation.Reply, error) {
				return conversation.Reply{}, emit("chunk")
			}},
			turns: 1,
			send:  func(*acp.TaskFrame) error { return emitErr },
		}
		msgsTurn, err := r.runTurn(t.Context(), initial, cutAnswer{messageID: "message-1"})
		msgs, reason, isDone := msgsTurn.messages, msgsTurn.reason, msgsTurn.isDone
		if !errors.Is(err, emitErr) || len(msgs) != 1 || reason != acp.StopReason_STOP_REASON_UNSPECIFIED || isDone {
			t.Errorf("got (%v, %v, %v, %v)", msgs, reason, isDone, err)
		}
		ansMsgs, ansReason, ansErr := r.answer(t.Context(), initial)
		if !errors.Is(ansErr, emitErr) || len(ansMsgs) != 1 || ansReason != acp.StopReason_STOP_REASON_UNSPECIFIED {
			t.Errorf("answer got (%v, %v, %v)", ansMsgs, ansReason, ansErr)
		}
	})

	t.Run("chat error", func(t *testing.T) {
		chatErr := errors.New("model down")
		r := &run{
			chat: stubChat{stream: func(context.Context, conversation.Turn, func(string) error) (conversation.Reply, error) {
				return conversation.Reply{}, chatErr
			}},
			turns: 1,
			send:  func(*acp.TaskFrame) error { return nil },
		}
		msgsTurn, err := r.runTurn(t.Context(), initial, cutAnswer{messageID: "message-1"})
		msgs, reason, isDone := msgsTurn.messages, msgsTurn.reason, msgsTurn.isDone
		if !errors.Is(err, errChat) || !errors.Is(err, chatErr) || len(msgs) != 1 || reason != acp.StopReason_STOP_REASON_UNSPECIFIED || isDone {
			t.Errorf("got (%v, %v, %v, %v)", msgs, reason, isDone, err)
		}
	})

	t.Run("tool send error", func(t *testing.T) {
		sendErr := errors.New("frame failed")
		r := &run{
			listed: map[string]conversation.Tool{},
			send:   func(*acp.TaskFrame) error { return sendErr },
		}
		msgs, err := r.runToolCalls(t.Context(), initial, []conversation.ToolCall{{ID: "t1", Name: "note_read"}})
		if !errors.Is(err, sendErr) || len(msgs) != 1 {
			t.Errorf("got (%v, %v), want 1 message and sendErr", msgs, err)
		}
	})
}

func noFolder() (string, error) { return "", errors.New("no folder granted") }
