package answer_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/usecase/answer"
)

// waitLimit bounds how long a test waits for calls that should already run side by side, so a run that
// makes them wait for each other fails instead of hanging.
const waitLimit = 10 * time.Second

// heldTools are the tools note_search and note_read, which read, and note_write, which writes. A call whose
// arguments name a gate waits until the test opens it or the call is canceled.
type heldTools struct {
	mu       sync.Mutex
	gates    map[string]chan struct{}
	failing  string
	events   []string
	started  chan string
	canceled []string
}

func newHeldTools(gated ...string) *heldTools {
	gates := map[string]chan struct{}{}
	for _, name := range gated {
		gates[name] = make(chan struct{})
	}
	return &heldTools{gates: gates, started: make(chan string, 16)}
}

func (h *heldTools) ListTools(context.Context) ([]conversation.Tool, error) {
	return []conversation.Tool{
		{Name: "note_search", Title: "Search the notes", IsReadOnly: true},
		{Name: "note_read", Title: "Read a note", IsReadOnly: true},
		{Name: "note_write", Title: "Write a note"},
	}, nil
}

func (h *heldTools) CallTool(ctx context.Context, name, arguments string, _ conversation.Scope) conversation.ToolResult {
	h.record("start " + arguments)
	h.started <- arguments
	if gate, isGated := h.gates[arguments]; isGated {
		select {
		case <-gate:
		case <-ctx.Done():
			h.mu.Lock()
			h.canceled = append(h.canceled, arguments)
			h.mu.Unlock()
			return conversation.ToolResult{Text: "error: canceled", IsError: true}
		}
	}
	h.record("end " + arguments)
	if arguments == h.failing {
		return conversation.ToolResult{Text: "error: the index is busy", IsError: true}
	}
	return conversation.ToolResult{Text: name + " found " + arguments}
}

func (h *heldTools) record(event string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events = append(h.events, event)
}

func (h *heldTools) open(name string) {
	close(h.gates[name])
}

func (h *heldTools) waitForStarts(t *testing.T, count int) []string {
	t.Helper()
	var names []string
	for len(names) < count {
		select {
		case name := <-h.started:
			names = append(names, name)
		case <-time.After(waitLimit):
			t.Fatalf("started %v, want %d calls running together", names, count)
		}
	}
	return names
}

func callsReply(calls ...conversation.ToolCall) conversation.Reply {
	return conversation.Reply{Message: conversation.Message{Role: "assistant", ToolCalls: calls}}
}

func newParallelAnswerer(t *testing.T, chat *scriptedChat, tools *heldTools) *answer.Answerer {
	t.Helper()
	now := newFakeClock(time.Date(2026, 3, 14, 9, 0, 0, 0, time.UTC))
	answerer, err := answer.New(answer.Parts{Store: staticSettings{}, Chat: chat, Models: meadowModels{}, Tools: tools, Transcripts: newTranscripts(t), ReportError: failOnError(t), Clock: now})
	if err != nil {
		t.Fatal(err)
	}
	return answerer
}

// taskEnd is what a task run in the background ended with.
type taskEnd struct {
	frames []*acp.TaskFrame
	err    error
}

func startTask(ctx context.Context, answerer *answer.Answerer, prompt string) <-chan taskEnd {
	ended := make(chan taskEnd, 1)
	go func() {
		var mu sync.Mutex
		var frames []*acp.TaskFrame
		_, err := answerer.RunTask(ctx, getWren(), &acp.TaskRequest{Prompt: prompt}, func(frame *acp.TaskFrame) error {
			mu.Lock()
			defer mu.Unlock()
			frames = append(frames, frame)
			return nil
		})
		ended <- taskEnd{frames: frames, err: err}
	}()
	return ended
}

func TestSearchesOfOneAnswerRunWhileTheFirstIsHeld(t *testing.T) {
	chat := &scriptedChat{replies: []conversation.Reply{callsReply(
		conversation.ToolCall{ID: "1", Name: "note_search", Arguments: "ferry"},
		conversation.ToolCall{ID: "2", Name: "note_search", Arguments: "harbor"},
		conversation.ToolCall{ID: "3", Name: "note_read", Arguments: "Trips/Ferry.md"},
	), textReply("found")}}
	tools := newHeldTools("ferry")
	ended := startTask(t.Context(), newParallelAnswerer(t, chat, tools), "when does the ferry leave")

	started := tools.waitForStarts(t, 3)
	tools.open("ferry")
	end := <-ended

	if end.err != nil {
		t.Fatal(end.err)
	}
	if !slices.Contains(started, "harbor") || !slices.Contains(started, "Trips/Ferry.md") {
		t.Errorf("started %v while ferry was held", started)
	}
}

func TestTheModelReadsOneResultPerCallInTheOrderOfTheCalls(t *testing.T) {
	chat := &scriptedChat{replies: []conversation.Reply{callsReply(
		conversation.ToolCall{ID: "1", Name: "note_search", Arguments: "ferry"},
		conversation.ToolCall{ID: "2", Name: "note_search", Arguments: "harbor"},
		conversation.ToolCall{ID: "3", Name: "note_search", Arguments: "lighthouse"},
	), textReply("found")}}
	tools := newHeldTools("ferry", "harbor", "lighthouse")
	tools.failing = "harbor"
	ended := startTask(t.Context(), newParallelAnswerer(t, chat, tools), "what is on the coast")

	tools.waitForStarts(t, 3)
	tools.open("lighthouse")
	tools.open("harbor")
	tools.open("ferry")
	end := <-ended

	if end.err != nil {
		t.Fatal(end.err)
	}
	sent := chat.turns[1].Messages
	results := sent[len(sent)-3:]
	want := []conversation.Message{
		{Role: "tool", ToolCallID: "1", Text: "note_search found ferry"},
		{Role: "tool", ToolCallID: "2", Text: "error: the index is busy"},
		{Role: "tool", ToolCallID: "3", Text: "note_search found lighthouse"},
	}
	for i := range want {
		if results[i].Role != want[i].Role || results[i].ToolCallID != want[i].ToolCallID || results[i].Text != want[i].Text {
			t.Errorf("result %d = %+v, want %+v", i, results[i], want[i])
		}
	}
	statuses := map[string]acp.ToolCallStatus{}
	for _, frame := range end.frames {
		if update := frame.GetToolCallUpdate(); update != nil {
			statuses[update.GetToolCallId()] = update.GetStatus()
		}
	}
	if statuses["1"] != acp.ToolCallStatus_TOOL_CALL_STATUS_COMPLETED || statuses["2"] != acp.ToolCallStatus_TOOL_CALL_STATUS_FAILED ||
		statuses["3"] != acp.ToolCallStatus_TOOL_CALL_STATUS_COMPLETED {
		t.Errorf("the statuses are %v", statuses)
	}
}

func TestAWriteWaitsForTheReadsBeforeItAndTheReadsAfterItWaitForIt(t *testing.T) {
	chat := &scriptedChat{replies: []conversation.Reply{callsReply(
		conversation.ToolCall{ID: "1", Name: "note_search", Arguments: "ferry"},
		conversation.ToolCall{ID: "2", Name: "note_read", Arguments: "Trips/Ferry.md"},
		conversation.ToolCall{ID: "3", Name: "note_write", Arguments: "Trips/Plan.md"},
		conversation.ToolCall{ID: "4", Name: "note_read", Arguments: "Trips/Plan.md"},
	), textReply("written")}}
	tools := newHeldTools()
	answerer := newParallelAnswerer(t, chat, tools)

	runTaskToEnd(t, answerer, &acp.TaskRequest{Prompt: "plan the trip"})

	tools.mu.Lock()
	defer tools.mu.Unlock()
	write := slices.Index(tools.events, "start Trips/Plan.md")
	if write < 0 || slices.Index(tools.events, "end ferry") > write || slices.Index(tools.events, "end Trips/Ferry.md") > write {
		t.Errorf("the write started before the reads ended: %v", tools.events)
	}
	if events := tools.events[write:]; !slices.Equal(events, []string{"start Trips/Plan.md", "end Trips/Plan.md", "start Trips/Plan.md", "end Trips/Plan.md"}) {
		t.Errorf("the read after the write ran alongside it: %v", tools.events)
	}
}

func TestACanceledTaskStopsEveryRunningReadAndStartsNoMore(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	chat := &scriptedChat{replies: []conversation.Reply{callsReply(
		conversation.ToolCall{ID: "1", Name: "note_search", Arguments: "ferry"},
		conversation.ToolCall{ID: "2", Name: "note_search", Arguments: "harbor"},
		conversation.ToolCall{ID: "3", Name: "note_search", Arguments: "lighthouse"},
		conversation.ToolCall{ID: "4", Name: "note_search", Arguments: "pier"},
		conversation.ToolCall{ID: "5", Name: "note_write", Arguments: "Trips/Plan.md"},
	), textReply("found")}}
	tools := newHeldTools("ferry", "harbor", "lighthouse", "pier")
	ended := startTask(ctx, newParallelAnswerer(t, chat, tools), "what is on the coast")

	started := tools.waitForStarts(t, 3)
	cancel()
	end := <-ended

	if !errors.Is(end.err, context.Canceled) || len(chat.turns) != 1 {
		t.Errorf("err = %v after %d turns, want context.Canceled after 1", end.err, len(chat.turns))
	}
	tools.mu.Lock()
	defer tools.mu.Unlock()
	slices.Sort(started)
	slices.Sort(tools.canceled)
	if !slices.Equal(tools.canceled, started) {
		t.Errorf("canceled %v, want every started call %v", tools.canceled, started)
	}
	if slices.Contains(tools.events, "start pier") || slices.Contains(tools.events, "start Trips/Plan.md") {
		t.Errorf("a call started after the first three were held or after the cancel: %v", tools.events)
	}
}
