package hostchat

import (
	"context"
	"errors"
	"maps"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
)

type fakeStream struct {
	frames   []*llm.ChatFrame
	finish   *llm.ChatFinish
	next     int
	err      error
	closeErr error
	closed   atomic.Bool
}

func (s *fakeStream) Next() bool {
	if s.next >= len(s.frames) {
		return false
	}
	s.next++
	return true
}

func (s *fakeStream) Frame() *llm.ChatFrame { return s.frames[s.next-1] }

func (s *fakeStream) Finish() *llm.ChatFinish { return s.finish }

func (s *fakeStream) Err() error {
	if s.next < len(s.frames) {
		return nil
	}
	return s.err
}

func (s *fakeStream) Close() error {
	s.closed.Store(true)
	return s.closeErr
}

func text(delta string) *llm.ChatFrame {
	return &llm.ChatFrame{Event: &llm.ChatFrame_TextDelta{TextDelta: delta}}
}

type asked struct {
	request  *llm.ChatRequest
	row      connection.PreferredRow
	priority connection.Priority
}

// answer is what a turn came to: the reply, the text spoken while it ran and what the chat was asked to open.
type answer struct {
	reply  conversation.Reply
	spoken []string
	got    asked
}

func ask(t *testing.T, stream *fakeStream, openErr error) (answer, error) {
	t.Helper()
	var got asked
	chat := New(func(_ context.Context, request *llm.ChatRequest, priority connection.Priority, row connection.PreferredRow) (Stream, error) {
		got = asked{request: request, row: row, priority: priority}
		if openErr != nil {
			return nil, openErr
		}
		return stream, nil
	})
	var spoken []string
	reply, err := chat.Stream(t.Context(), conversation.Turn{
		Messages: []conversation.Message{
			{Role: "user", Text: "hi"},
			{Role: "assistant", ToolCalls: []conversation.ToolCall{{ID: "c1", Name: "note_read", Arguments: "{}"}}},
			{Role: "tool", ToolCallID: "c1", Text: "found"},
		},
		Tools:       []conversation.Tool{{Name: "note_read", Description: "Reads", Parameters: []byte(`{"type":"object"}`)}},
		Temperature: new(0.5), MaxTokens: 64,
		Model: conversation.Model{ConnectionID: "c-meadow", Field: "model", ID: "wren-2"},
	}, func(text string) error {
		spoken = append(spoken, text)
		return nil
	})
	return answer{reply: reply, spoken: spoken, got: got}, err
}

func TestATurnIsAskedForInteractivelyWithTheMessagesToolsAndOptions(t *testing.T) {
	gotAnswer, err := ask(t, &fakeStream{finish: &llm.ChatFinish{}}, nil)
	got := gotAnswer.got

	if err != nil {
		t.Fatal(err)
	}
	if got.priority != connection.PriorityInteractive {
		t.Errorf("priority = %v, want interactive: a person waits for the answer", got.priority)
	}
	request := got.request
	if len(request.GetMessages()) != 3 || request.GetMessages()[1].GetToolCalls()[0].GetId() != "c1" || request.GetMessages()[2].GetToolCallId() != "c1" {
		t.Errorf("messages = %+v", request.GetMessages())
	}
	if len(request.GetTools()) != 1 || request.GetTools()[0].GetName() != "note_read" || request.Temperature == nil || request.GetTemperature() != 0.5 || request.GetMaxTokens() != 64 {
		t.Errorf("tools = %+v, temperature = %v, max tokens = %d", request.GetTools(), request.Temperature, request.GetMaxTokens())
	}
}

func TestTheConnectionAndTheModelOfTheTurnAreAskedAlone(t *testing.T) {
	gotAnswer, err := ask(t, &fakeStream{finish: &llm.ChatFinish{}}, nil)
	got := gotAnswer.got

	if err != nil {
		t.Fatal(err)
	}
	if got.row.ConnectionID != "c-meadow" || !maps.Equal(got.row.Options, map[string]string{"model": "wren-2"}) || !got.row.IsExclusive {
		t.Errorf("the row asked is %+v, want c-meadow with wren-2 alone", got.row)
	}
}

func TestTheTextAndTheCallsOfTheStreamMakeTheReply(t *testing.T) {
	stream := &fakeStream{frames: []*llm.ChatFrame{
		text("Let me "), text("look. "),
		{Event: &llm.ChatFrame_ToolCall{ToolCall: &llm.ToolCall{Id: "c2", Name: "note_read", ArgumentsJson: `{"path":"A.md"}`}}},
		{Event: &llm.ChatFrame_ToolCall{ToolCall: &llm.ToolCall{Id: "c3", Name: "note_read", ArgumentsJson: `{"path":"B.md"}`}}},
	}, finish: &llm.ChatFinish{Reason: llm.FinishReason_FINISH_REASON_TOOL_CALLS}}

	replyAnswer, err := ask(t, stream, nil)
	reply, spoken := replyAnswer.reply, replyAnswer.spoken

	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(spoken, "|") != "Let me |look. " || reply.Message.Text != "Let me look. " || reply.Message.Role != "assistant" {
		t.Errorf("spoken %v, reply %+v", spoken, reply)
	}
	if len(reply.Message.ToolCalls) != 2 || reply.Message.ToolCalls[0].Arguments != `{"path":"A.md"}` || reply.IsCut ||
		reply.Message.ToolCalls[0].About != "A.md" || reply.Message.ToolCalls[0].Path != "A.md" || reply.Message.ToolCalls[1].Path != "B.md" {
		t.Errorf("reply = %+v", reply)
	}
}

func TestAnAnswerEndedByTheLengthLimitIsTruncated(t *testing.T) {
	stream := &fakeStream{frames: []*llm.ChatFrame{text("The plan")}, finish: &llm.ChatFinish{Reason: llm.FinishReason_FINISH_REASON_LENGTH}}

	replyAnswer, err := ask(t, stream, nil)
	reply := replyAnswer.reply

	if err != nil || !reply.IsCut {
		t.Errorf("reply = %+v, %v", reply, err)
	}
}

func TestEveryStreamOfTheModelIsClosed(t *testing.T) {
	stream := &fakeStream{frames: []*llm.ChatFrame{text("hi")}, finish: &llm.ChatFinish{Reason: llm.FinishReason_FINISH_REASON_STOP}}

	if _, err := ask(t, stream, nil); err != nil {
		t.Fatal(err)
	}

	if !stream.closed.Load() {
		t.Error("the stream of the model was left open")
	}

	closeErr := errors.New("close failed")
	streamWithErr := &fakeStream{frames: []*llm.ChatFrame{text("hi")}, finish: &llm.ChatFinish{Reason: llm.FinishReason_FINISH_REASON_STOP}, closeErr: closeErr}
	if _, err := ask(t, streamWithErr, nil); !errors.Is(err, closeErr) {
		t.Errorf("close error = %v, want %v", err, closeErr)
	}

	emitErr := errors.New("emit failed")
	chat := New(func(context.Context, *llm.ChatRequest, connection.Priority, connection.PreferredRow) (Stream, error) {
		return &fakeStream{frames: []*llm.ChatFrame{text("one"), text("two")}, finish: &llm.ChatFinish{}}, nil
	})
	if _, err := chat.Stream(t.Context(), conversation.Turn{}, func(string) error { return emitErr }); !errors.Is(err, emitErr) {
		t.Errorf("emit error = %v, want %v", err, emitErr)
	}
}

// The use case decides what a failure of the rows means, so the error of the core reaches it as it is.
func TestTheErrorOfTheCoreReachesTheCaller(t *testing.T) {
	failure := &connection.AllFailedError{Failures: []connection.Failure{{ConnectionName: "Ferry API", Reason: "unavailable"}}}

	_, err := ask(t, nil, failure)

	if !errors.Is(err, failure) {
		t.Errorf("err = %v, want the failure of the rows", err)
	}
}

func TestAFailureInTheMiddleOfTheStreamKeepsTheText(t *testing.T) {
	stream := &fakeStream{frames: []*llm.ChatFrame{text("The plan is ")}, err: connection.ErrNoConnection}

	replyAnswer, err := ask(t, stream, nil)
	reply, spoken := replyAnswer.reply, replyAnswer.spoken

	if !errors.Is(err, connection.ErrNoConnection) || strings.Join(spoken, "") != "The plan is " || reply.Message.Text != "The plan is " {
		t.Errorf("err = %v, spoken %v, reply %+v", err, spoken, reply)
	}
}

func TestTheSubjectOfACallIsItsQueryAboutOrTitleElseItsPath(t *testing.T) {
	cases := []struct {
		name, arguments, about, path string
	}{
		{"a query before a path", `{"query":"ferry times","path":"Trips"}`, "ferry times", "Trips"},
		{"empty query before about", `{"query":"","about":"ferry"}`, "ferry", ""},
		{"a title", `{"title":"Ferry","file":"Trips/Ferry.md"}`, "Ferry", "Trips/Ferry.md"},
		{"only a path", `{"path":"Trips/Ferry.md"}`, "Trips/Ferry.md", "Trips/Ferry.md"},
		{"no subject", `{"limit":5}`, "", ""},
		{"arguments that are not JSON", `{"path":"A.md",`, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stream := &fakeStream{frames: []*llm.ChatFrame{
				{Event: &llm.ChatFrame_ToolCall{ToolCall: &llm.ToolCall{Id: "c1", Name: "note_search", ArgumentsJson: c.arguments}}},
			}, finish: &llm.ChatFinish{Reason: llm.FinishReason_FINISH_REASON_TOOL_CALLS}}

			replyAnswer, err := ask(t, stream, nil)
			reply := replyAnswer.reply

			if err != nil {
				t.Fatal(err)
			}
			if call := reply.Message.ToolCalls[0]; call.About != c.about || call.Path != c.path {
				t.Errorf("about %q, path %q, want %q, %q", call.About, call.Path, c.about, c.path)
			}
		})
	}
}

func TestNewFromEnvironment(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "")
	if chat, conns, err := NewFromEnvironment(); chat != nil || conns != nil || err == nil {
		t.Fatalf("missing env: got (%v, %v, %v), want nil, nil, error", chat, conns, err)
	}

	t.Setenv(hostcall.HostPortEnv, "19090")
	if chat, conns, err := NewFromEnvironment(); chat == nil || conns == nil || err != nil {
		t.Fatalf("valid env: got (%v, %v, %v), want non-nil, non-nil, nil", chat, conns, err)
	}
}

func TestStreamEmitErrorKeepsPartialReply(t *testing.T) {
	emitErr := errors.New("emit failed")
	chat := New(func(context.Context, *llm.ChatRequest, connection.Priority, connection.PreferredRow) (Stream, error) {
		return &fakeStream{
			frames: []*llm.ChatFrame{
				{Event: &llm.ChatFrame_ToolCall{ToolCall: &llm.ToolCall{Id: "c1", Name: "note_read", ArgumentsJson: `{}`}}},
				text("hello"),
			},
			finish: &llm.ChatFinish{},
		}, nil
	})
	reply, err := chat.Stream(t.Context(), conversation.Turn{}, func(string) error { return emitErr })
	if !errors.Is(err, emitErr) {
		t.Fatalf("err = %v, want %v", err, emitErr)
	}
	if reply.Message.Role != "assistant" || len(reply.Message.ToolCalls) != 1 {
		t.Errorf("reply = %+v, want assistant role with 1 tool call", reply)
	}
}
