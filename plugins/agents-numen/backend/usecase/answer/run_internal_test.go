package answer

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
)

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
		ansReason, ansErr := r.answer(t.Context(), initial)
		if !errors.Is(ansErr, emitErr) || ansReason != acp.StopReason_STOP_REASON_UNSPECIFIED {
			t.Errorf("answer got (%v, %v)", ansReason, ansErr)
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
