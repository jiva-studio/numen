package exposetools

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

type fakeToolClient struct {
	mu       sync.Mutex
	tools    []*tools.ToolInfo
	lastCall *tools.Call
	callResp *tools.CallResponse
	callErr  error
	listErr  error
}

func (f *fakeToolClient) ListTools(_ context.Context) (tools.ToolList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listErr != nil {
		return tools.ToolList{}, f.listErr
	}
	return tools.ToolList{Tools: f.tools}, nil
}

func (f *fakeToolClient) InvokeTool(_ context.Context, call tools.Call) (*tools.CallResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastCall = &call
	if f.callErr != nil {
		return nil, f.callErr
	}
	if f.callResp != nil {
		return f.callResp, nil
	}
	return &tools.CallResponse{
		Result: &tools.CallResult{
			Text: "default answer",
		},
	}, nil
}

type recordingRegistry struct {
	added   []*tools.ToolInfo
	calls   map[string]func(context.Context, []byte) (*tools.CallResponse, error)
	removed []string
}

func newRecordingRegistry() *recordingRegistry {
	return &recordingRegistry{calls: map[string]func(context.Context, []byte) (*tools.CallResponse, error){}}
}

func (r *recordingRegistry) Add(tool *tools.ToolInfo, call func(context.Context, []byte) (*tools.CallResponse, error)) {
	r.added = append(r.added, tool)
	r.calls[tool.GetName()] = call
}

func (r *recordingRegistry) Remove(names ...string) {
	r.removed = append(r.removed, names...)
}

func (r *recordingRegistry) addedNames() []string {
	names := make([]string, 0, len(r.added))
	for _, tool := range r.added {
		names = append(names, tool.GetName())
	}
	slices.Sort(names)
	return names
}

func reportNothing(error) {}

func TestSyncToolsRegistersTheDeclaredToolsAndKeepsTheirInstructions(t *testing.T) {
	t.Parallel()

	client := &fakeToolClient{
		tools: []*tools.ToolInfo{
			{Name: ""},
			{Name: "note_read", Instructions: []string{"Read before editing.", "Keep links intact."}},
			{Name: "note_write", Instructions: []string{"Keep links intact.", "Write UTF-8 text."}},
			{Name: "note_delete"},
		},
	}
	registry := newRecordingRegistry()
	agg := NewAggregator(client, registry, reportNothing)

	if err := agg.SyncTools(t.Context()); err != nil {
		t.Fatalf("SyncTools failed: %v", err)
	}

	if got, want := registry.addedNames(), []string{"note_delete", "note_read", "note_write"}; !slices.Equal(got, want) {
		t.Errorf("the registry was given %v, want %v", got, want)
	}
	wantInstructions := "Read before editing. Keep links intact. Write UTF-8 text."
	if got := agg.GetInstructions(); got != wantInstructions {
		t.Errorf("GetInstructions() = %q, want %q", got, wantInstructions)
	}
}

func TestSyncToolsWithoutAHostOrARegistryDoesNothing(t *testing.T) {
	t.Parallel()

	client := &fakeToolClient{tools: []*tools.ToolInfo{{Name: "note_read"}}}
	if err := NewAggregator(client, nil, reportNothing).SyncTools(t.Context()); err != nil {
		t.Fatalf("SyncTools with no registry failed: %v", err)
	}
	registry := newRecordingRegistry()
	if err := NewAggregator(nil, registry, reportNothing).SyncTools(t.Context()); err != nil {
		t.Fatalf("SyncTools with no host failed: %v", err)
	}
	if len(registry.added) != 0 {
		t.Errorf("the registry was given %v without a host", registry.addedNames())
	}
}

func TestSyncToolsRemovesTheToolsTheHostNoLongerLists(t *testing.T) {
	t.Parallel()

	client := &fakeToolClient{tools: []*tools.ToolInfo{{Name: "note_read"}, {Name: "note_write"}, {Name: "note_delete"}}}
	registry := newRecordingRegistry()
	agg := NewAggregator(client, registry, reportNothing)
	if err := agg.SyncTools(t.Context()); err != nil {
		t.Fatal(err)
	}

	client.tools = []*tools.ToolInfo{{Name: "note_read"}, {Name: "note_write"}}
	if err := agg.SyncTools(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"note_delete"}; !slices.Equal(registry.removed, want) {
		t.Fatalf("one tool left the listing and %v were removed, want %v", registry.removed, want)
	}

	registry.removed = nil
	client.tools = []*tools.ToolInfo{{Name: "note_search"}}
	if err := agg.SyncTools(t.Context()); err != nil {
		t.Fatal(err)
	}
	slices.Sort(registry.removed)
	if want := []string{"note_read", "note_write"}; !slices.Equal(registry.removed, want) {
		t.Errorf("two tools left the listing and %v were removed, want %v", registry.removed, want)
	}
}

func TestSyncToolsReturnsTheFailureToListTheHostTools(t *testing.T) {
	t.Parallel()

	sentinelErr := errors.New("host list error")
	agg := NewAggregator(&fakeToolClient{listErr: sentinelErr}, newRecordingRegistry(), reportNothing)

	if err := agg.SyncTools(t.Context()); !errors.Is(err, sentinelErr) {
		t.Fatalf("expected wrapped sentinelErr, got %v", err)
	}
}

func TestSyncReportsTheFailureToListTheHostTools(t *testing.T) {
	t.Parallel()

	sentinelErr := errors.New("host list error")
	var reported []error
	agg := NewAggregator(&fakeToolClient{listErr: sentinelErr}, newRecordingRegistry(), func(err error) { reported = append(reported, err) })

	agg.Sync(t.Context())

	if len(reported) != 1 || !errors.Is(reported[0], sentinelErr) {
		t.Errorf("reported %v, want the failure to list", reported)
	}
}

func TestSyncToolsSkipsUnchangedToolsOnSync(t *testing.T) {
	t.Parallel()

	client := &fakeToolClient{
		tools: []*tools.ToolInfo{
			{Name: "note_read", Description: "Reads a note", InputSchema: []byte(`{"type":"object"}`)},
			{Name: "note_write", Description: "Writes a note", InputSchema: []byte(`{"type":"object"}`)},
		},
	}
	registry := newRecordingRegistry()
	agg := NewAggregator(client, registry, reportNothing)

	if err := agg.SyncTools(t.Context()); err != nil {
		t.Fatalf("first SyncTools failed: %v", err)
	}
	if len(registry.added) != 2 {
		t.Fatalf("first sync added %d tools, want 2", len(registry.added))
	}

	registry.added = nil
	client.tools = []*tools.ToolInfo{
		{Name: "note_read", Description: "Reads a note", InputSchema: []byte(`{"type":"object"}`)},
		{Name: "note_write", Description: "Writes a note and updates links", InputSchema: []byte(`{"type":"object"}`)},
	}

	if err := agg.SyncTools(t.Context()); err != nil {
		t.Fatalf("second SyncTools failed: %v", err)
	}
	if len(registry.added) != 1 || registry.added[0].GetName() != "note_write" {
		t.Fatalf("second sync added %v, want only updated note_write", registry.addedNames())
	}
}

func TestARegisteredToolCallsTheHostWithTheArgumentsOfTheClient(t *testing.T) {
	t.Parallel()

	answer := &tools.CallResponse{Result: &tools.CallResult{Text: "note content here", Structured: []byte(`{"found":true}`)}}
	client := &fakeToolClient{tools: []*tools.ToolInfo{{Name: "note_read"}}, callResp: answer}
	registry := newRecordingRegistry()
	if err := NewAggregator(client, registry, reportNothing).SyncTools(t.Context()); err != nil {
		t.Fatal(err)
	}

	got, err := registry.calls["note_read"](t.Context(), []byte(`{"path":"a.md"}`))

	if err != nil || got != answer {
		t.Fatalf("the call answered %v, %v, want the answer of the host", got, err)
	}
	if client.lastCall.GetName() != "note_read" || string(client.lastCall.GetArguments()) != `{"path":"a.md"}` {
		t.Fatalf("the host was called with %v", client.lastCall)
	}
}

func TestExecuteToolAnswersAnErrorResultWithoutAHost(t *testing.T) {
	t.Parallel()

	res, err := NewAggregator(nil, newRecordingRegistry(), reportNothing).ExecuteTool(t.Context(), "note_read", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.GetResult().GetIsError() || res.GetResult().GetText() != "no host client configured" {
		t.Errorf("answered %+v, want the error result \"no host client configured\"", res.GetResult())
	}
}

func TestExecuteToolReturnsTheCodeTheHostRefusesWith(t *testing.T) {
	t.Parallel()

	client := &fakeToolClient{callResp: &tools.CallResponse{Error: tools.ErrorCodeUnknownTool}}

	res, err := NewAggregator(client, newRecordingRegistry(), reportNothing).ExecuteTool(t.Context(), "unknown_tool", nil)

	if err != nil || res.GetError() != tools.ErrorCodeUnknownTool {
		t.Fatalf("answered %+v, %v, want the code unknown tool", res, err)
	}
}

func TestExecuteToolWrapsTheTransportFailure(t *testing.T) {
	t.Parallel()

	sentinelErr := errors.New("connection reset")
	agg := NewAggregator(&fakeToolClient{callErr: sentinelErr}, newRecordingRegistry(), reportNothing)

	if _, err := agg.ExecuteTool(t.Context(), "note_read", nil); !errors.Is(err, sentinelErr) {
		t.Fatalf("expected wrapped sentinelErr, got %v", err)
	}
}
