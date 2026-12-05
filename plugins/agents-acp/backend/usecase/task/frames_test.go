package task

import (
	"errors"
	"testing"

	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/toolarguments"
)

func TestSendErrorFormattingAndUnwrap(t *testing.T) {
	inner := errors.New("stream closed")
	err := &sendError{err: inner}
	if err.Error() != "stream closed" {
		t.Fatalf("Error() = %q, want %q", err.Error(), "stream closed")
	}
	if !errors.Is(err, inner) {
		t.Fatalf("errors.Is(err, inner) = false, want true")
	}
}

func TestTurnIsAllowed(t *testing.T) {
	listed := map[string]*tools.ToolInfo{
		"note_read": {Name: "note_read"},
	}
	tr := newTurn(listed, toolarguments.Codec{}, func(*contract.TaskFrame) error { return nil })
	if !tr.IsAllowed("note_read") {
		t.Fatal("IsAllowed(note_read) = false, want true")
	}
	if tr.IsAllowed("shell_exec") {
		t.Fatal("IsAllowed(shell_exec) = true, want false")
	}
}

func TestTurnHandleUpdateChunksThoughtsAndPlan(t *testing.T) {
	var frames []*contract.TaskFrame
	tr := newTurn(nil, toolarguments.Codec{}, func(frame *contract.TaskFrame) error {
		frames = append(frames, frame)
		return nil
	})

	// Empty update produces no frame.
	if err := tr.HandleUpdate(acp.Update{}); err != nil {
		t.Fatalf("HandleUpdate(empty) = %v", err)
	}
	if len(frames) != 0 {
		t.Fatalf("len(frames) = %d, want 0", len(frames))
	}

	// Consecutive chunks without message ID share m1.
	if err := tr.HandleUpdate(acp.Update{Chunk: &acp.Chunk{Text: "hello "}}); err != nil {
		t.Fatal(err)
	}
	if err := tr.HandleUpdate(acp.Update{Chunk: &acp.Chunk{Text: "world"}}); err != nil {
		t.Fatal(err)
	}
	// Explicit message ID is preserved.
	if err := tr.HandleUpdate(acp.Update{Chunk: &acp.Chunk{MessageID: "custom-msg", Text: "!"}}); err != nil {
		t.Fatal(err)
	}

	// Thought ends the previous message, bumping counter to 2.
	if err := tr.HandleUpdate(acp.Update{Thought: &acp.Chunk{Text: "thinking"}}); err != nil {
		t.Fatal(err)
	}
	// Explicit thought message ID is preserved.
	if err := tr.HandleUpdate(acp.Update{Thought: &acp.Chunk{MessageID: "t-custom", Text: "more"}}); err != nil {
		t.Fatal(err)
	}

	// Next chunk gets m2.
	if err := tr.HandleUpdate(acp.Update{Chunk: &acp.Chunk{Text: "after thought"}}); err != nil {
		t.Fatal(err)
	}

	// Plan ends message (counter -> 3) and maps all priorities and statuses.
	if err := tr.HandleUpdate(acp.Update{Plan: &acp.Plan{Entries: []acp.PlanEntry{
		{Content: "step 1", Priority: "high", Status: "pending"},
		{Content: "step 2", Priority: "medium", Status: "in_progress"},
		{Content: "step 3", Priority: "low", Status: "completed"},
		{Content: "step 4", Priority: "other", Status: "unknown"},
	}}}); err != nil {
		t.Fatal(err)
	}

	// Next chunk gets m3.
	if err := tr.HandleUpdate(acp.Update{Chunk: &acp.Chunk{Text: "after plan"}}); err != nil {
		t.Fatal(err)
	}

	if len(frames) != 8 {
		t.Fatalf("len(frames) = %d, want 8", len(frames))
	}
	if got := frames[0].GetAgentMessageChunk().GetMessageId(); got != "m1" {
		t.Errorf("frame[0] msg id = %q, want m1", got)
	}
	if got := frames[1].GetAgentMessageChunk().GetMessageId(); got != "m1" {
		t.Errorf("frame[1] msg id = %q, want m1", got)
	}
	if got := frames[2].GetAgentMessageChunk().GetMessageId(); got != "custom-msg" {
		t.Errorf("frame[2] msg id = %q, want custom-msg", got)
	}
	if got := frames[3].GetAgentThoughtChunk().GetMessageId(); got != "t2" {
		t.Errorf("frame[3] thought id = %q, want t2", got)
	}
	if got := frames[4].GetAgentThoughtChunk().GetMessageId(); got != "t-custom" {
		t.Errorf("frame[4] thought id = %q, want t-custom", got)
	}
	if got := frames[5].GetAgentMessageChunk().GetMessageId(); got != "m2" {
		t.Errorf("frame[5] msg id = %q, want m2", got)
	}
	planEntries := frames[6].GetPlan().GetEntries()
	if len(planEntries) != 4 {
		t.Fatalf("plan entries = %d, want 4", len(planEntries))
	}
	if planEntries[0].GetPriority() != contract.PlanEntryPriority_PLAN_ENTRY_PRIORITY_HIGH ||
		planEntries[0].GetStatus() != contract.PlanEntryStatus_PLAN_ENTRY_STATUS_PENDING {
		t.Errorf("entry[0] = %+v", planEntries[0])
	}
	if planEntries[1].GetPriority() != contract.PlanEntryPriority_PLAN_ENTRY_PRIORITY_MEDIUM ||
		planEntries[1].GetStatus() != contract.PlanEntryStatus_PLAN_ENTRY_STATUS_IN_PROGRESS {
		t.Errorf("entry[1] = %+v", planEntries[1])
	}
	if planEntries[2].GetPriority() != contract.PlanEntryPriority_PLAN_ENTRY_PRIORITY_LOW ||
		planEntries[2].GetStatus() != contract.PlanEntryStatus_PLAN_ENTRY_STATUS_COMPLETED {
		t.Errorf("entry[2] = %+v", planEntries[2])
	}
	if planEntries[3].GetPriority() != contract.PlanEntryPriority_PLAN_ENTRY_PRIORITY_UNSPECIFIED ||
		planEntries[3].GetStatus() != contract.PlanEntryStatus_PLAN_ENTRY_STATUS_UNSPECIFIED {
		t.Errorf("entry[3] = %+v", planEntries[3])
	}
	if got := frames[7].GetAgentMessageChunk().GetMessageId(); got != "m3" {
		t.Errorf("frame[7] msg id = %q, want m3", got)
	}
}

func TestTurnHandleUpdateToolLifecycle(t *testing.T) {
	listed := map[string]*tools.ToolInfo{
		"note_read":  {Name: "note_read", Title: "Read note", Effect: tools.ReadOnly},
		"note_write": {Name: "note_write", Title: "", Effect: tools.ReadWrite},
	}
	var frames []*contract.TaskFrame
	tr := newTurn(listed, toolarguments.Codec{}, func(frame *contract.TaskFrame) error {
		frames = append(frames, frame)
		return nil
	})

	// 1. Served ReadOnly tool with nil status -> defaults to PENDING; with path argument.
	if err := tr.HandleUpdate(acp.Update{Tool: &acp.ToolUpdate{
		ID:        "c1",
		Name:      "note_read",
		Arguments: []byte(`{"path":"notes/a.md"}`),
	}}); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 {
		t.Fatalf("len(frames) = %d, want 1", len(frames))
	}
	tc := frames[0].GetToolCall()
	if tc.GetTitle() != "Read note" || tc.GetKind() != contract.ToolKind_TOOL_KIND_READ ||
		tc.GetStatus() != contract.ToolCallStatus_TOOL_CALL_STATUS_PENDING {
		t.Fatalf("first tool call = %+v", tc)
	}
	if len(tc.GetLocations()) != 1 || tc.GetLocations()[0].GetPath() != "notes/a.md" {
		t.Fatalf("locations = %+v, want notes/a.md", tc.GetLocations())
	}

	// Update c1 to in_progress, then completed.
	if err := tr.HandleUpdate(acp.Update{Tool: &acp.ToolUpdate{
		ID:     "c1",
		Status: new("in_progress"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := tr.HandleUpdate(acp.Update{Tool: &acp.ToolUpdate{
		ID:     "c1",
		Status: new("completed"),
		Output: []byte(`{"ok":true}`),
	}}); err != nil {
		t.Fatal(err)
	}
	// Further update after completed is ignored.
	if err := tr.HandleUpdate(acp.Update{Tool: &acp.ToolUpdate{
		ID:     "c1",
		Status: new("failed"),
	}}); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 3 {
		t.Fatalf("len(frames) after ignored post-final = %d, want 3", len(frames))
	}

	// 2. Served ReadWrite tool with empty title (falls back to name) and immediate diffs -> emits ToolCall + ToolCallUpdate.
	if err := tr.HandleUpdate(acp.Update{Tool: &acp.ToolUpdate{
		ID:        "c2",
		Name:      "note_write",
		Status:    new("pending"),
		Arguments: []byte(`{}`),
		Diffs:     []acp.Diff{{Path: "notes/b.md", OldText: "old", NewText: "new"}},
	}}); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 5 {
		t.Fatalf("len(frames) after tool with diffs = %d, want 5", len(frames))
	}
	tc2 := frames[3].GetToolCall()
	if tc2.GetTitle() != "note_write" || tc2.GetKind() != contract.ToolKind_TOOL_KIND_EDIT {
		t.Fatalf("c2 tool call = %+v", tc2)
	}
	upd2 := frames[4].GetToolCallUpdate()
	if len(upd2.GetDiffs()) != 1 || upd2.GetDiffs()[0].GetPath() != "notes/b.md" {
		t.Fatalf("c2 diffs = %+v", upd2.GetDiffs())
	}

	// 3. Unserved tool starting with title/kind and changing them on update, ending as failed.
	if err := tr.HandleUpdate(acp.Update{Tool: &acp.ToolUpdate{
		ID:     "c3",
		Title:  new("Run command"),
		Kind:   new("execute"),
		Status: new("in_progress"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := tr.HandleUpdate(acp.Update{Tool: &acp.ToolUpdate{
		ID:     "c3",
		Title:  new("Search files"),
		Kind:   new("search"),
		Status: new("failed"),
	}}); err != nil {
		t.Fatal(err)
	}
	upd3 := frames[len(frames)-1].GetToolCallUpdate()
	if upd3.GetTitle() != "Search files" || upd3.GetKind() != contract.ToolKind_TOOL_KIND_SEARCH ||
		upd3.GetStatus() != contract.ToolCallStatus_TOOL_CALL_STATUS_FAILED {
		t.Fatalf("c3 update = %+v", upd3)
	}

	// 4. First report already final -> emits ToolCall + ToolCallUpdate.
	before := len(frames)
	if err := tr.HandleUpdate(acp.Update{Tool: &acp.ToolUpdate{
		ID:     "c4",
		Status: new("completed"),
	}}); err != nil {
		t.Fatal(err)
	}
	if len(frames) != before+2 {
		t.Fatalf("immediate final emitted %d frames, want 2", len(frames)-before)
	}
}

func TestTurnSendErrorPropagates(t *testing.T) {
	wantErr := errors.New("broken pipe")
	tr := newTurn(nil, toolarguments.Codec{}, func(*contract.TaskFrame) error { return wantErr })

	err := tr.HandleUpdate(acp.Update{Tool: &acp.ToolUpdate{ID: "c1"}})
	failed, ok := errors.AsType[*sendError](err)
	if !ok || !errors.Is(failed, wantErr) {
		t.Fatalf("HandleUpdate error = %v, want sendError wrapping %v", err, wantErr)
	}
}

func TestReadKindStatusAndStopReason(t *testing.T) {
	kindCases := map[string]contract.ToolKind{
		"read":    contract.ToolKind_TOOL_KIND_READ,
		"edit":    contract.ToolKind_TOOL_KIND_EDIT,
		"delete":  contract.ToolKind_TOOL_KIND_DELETE,
		"move":    contract.ToolKind_TOOL_KIND_MOVE,
		"search":  contract.ToolKind_TOOL_KIND_SEARCH,
		"execute": contract.ToolKind_TOOL_KIND_EXECUTE,
		"think":   contract.ToolKind_TOOL_KIND_THINK,
		"fetch":   contract.ToolKind_TOOL_KIND_FETCH,
		"custom":  contract.ToolKind_TOOL_KIND_OTHER,
	}
	for input, want := range kindCases {
		if got := readKind(input); got != want {
			t.Errorf("readKind(%q) = %v, want %v", input, got, want)
		}
	}

	if got := readStatus(nil); got != contract.ToolCallStatus_TOOL_CALL_STATUS_UNSPECIFIED {
		t.Errorf("readStatus(nil) = %v, want UNSPECIFIED", got)
	}
	if got := readStatus(new("unknown")); got != contract.ToolCallStatus_TOOL_CALL_STATUS_UNSPECIFIED {
		t.Errorf("readStatus(unknown) = %v, want UNSPECIFIED", got)
	}

	stopCases := []struct {
		in   acp.StopReason
		want contract.StopReason
	}{
		{acp.StopReason("canceled"), contract.StopReason_STOP_REASON_CANCELED},
		{acp.StopEndTurn, contract.StopReason_STOP_REASON_END_TURN},
		{acp.StopMaxTokens, contract.StopReason_STOP_REASON_MAX_TOKENS},
		{acp.StopMaxTurnRequests, contract.StopReason_STOP_REASON_MAX_TURN_REQUESTS},
		{acp.StopRefusal, contract.StopReason_STOP_REASON_REFUSAL},
		{acp.StopReason("other"), contract.StopReason_STOP_REASON_UNSPECIFIED},
	}
	for _, tc := range stopCases {
		if got := writeStopReason(tc.in); got != tc.want {
			t.Errorf("writeStopReason(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
