package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

type answer struct {
	response *tools.CallResponse
	err      error
}

func (a answer) call(context.Context, []byte) (*tools.CallResponse, error) { return a.response, a.err }

func connect(t *testing.T, server *Server) *sdk.ClientSession {
	t.Helper()
	serverSide, clientSide := sdk.NewInMemoryTransports()
	if _, err := server.GetServer().Connect(t.Context(), serverSide, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test-client"}, nil).Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeAndCheck(t, session) })
	return session
}

func closeAndCheck(tb testing.TB, c io.Closer) {
	tb.Helper()
	if err := c.Close(); err != nil {
		tb.Errorf("close: %v", err)
	}
}

func listNames(t *testing.T, session *sdk.ClientSession) []string {
	t.Helper()
	listed, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	return names
}

func TestAddOffersTheToolsWithTheirAnnotationsAndSchemas(t *testing.T) {
	t.Parallel()
	server := New()
	server.Add(&tools.ToolInfo{
		Name: "note_read", Title: "Read Note", Description: "Reads note contents", Effect: tools.ReadOnly,
		InputSchema:  []byte(`{"type":"object","properties":{"path":{"type":"string"}}}`),
		OutputSchema: []byte(`{"type":"object","properties":{"text":{"type":"string"}}}`),
	}, answer{}.call)
	server.Add(&tools.ToolInfo{Name: "note_write", Effect: tools.ReadWrite, InputSchema: []byte(`{"type":"object"}`)}, answer{}.call)

	listed, err := connect(t, server).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(listed.Tools) != 2 {
		t.Fatalf("the MCP server lists %d tools, want 2", len(listed.Tools))
	}
	for _, tool := range listed.Tools {
		switch tool.Name {
		case "note_read":
			if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
				t.Errorf("expected ReadOnlyHint true for note_read, got %+v", tool.Annotations)
			}
			if tool.OutputSchema == nil {
				t.Error("expected non-nil OutputSchema for note_read")
			}
		case "note_write":
			if tool.Annotations == nil || tool.Annotations.ReadOnlyHint {
				t.Errorf("expected ReadOnlyHint false for note_write, got %+v", tool.Annotations)
			}
			if tool.OutputSchema != nil {
				t.Errorf("expected nil OutputSchema for note_write, got %v", tool.OutputSchema)
			}
		default:
			t.Errorf("unexpected tool in list: %s", tool.Name)
		}
	}
}

func TestRemoveStopsOfferingTheTools(t *testing.T) {
	t.Parallel()
	server := New()
	for _, name := range []string{"note_read", "note_write", "note_delete"} {
		server.Add(&tools.ToolInfo{Name: name, InputSchema: []byte(`{"type":"object"}`)}, answer{}.call)
	}
	session := connect(t, server)

	server.Remove("note_delete")
	if got, want := listNames(t, session), []string{"note_read", "note_write"}; !slices.Equal(got, want) {
		t.Fatalf("after removing one the server lists %v, want %v", got, want)
	}

	server.Remove("note_read", "note_write")
	if got := listNames(t, session); len(got) != 0 {
		t.Errorf("after removing two more the server lists %v, want none", got)
	}
}

func callTool(t *testing.T, a answer) *sdk.CallToolResult {
	t.Helper()
	server := New()
	server.Add(&tools.ToolInfo{Name: "note_read", InputSchema: []byte(`{"type":"object"}`)}, a.call)
	result, err := connect(t, server).CallTool(t.Context(), &sdk.CallToolParams{Name: "note_read"})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func contentText(t *testing.T, result *sdk.CallToolResult) string {
	t.Helper()
	if len(result.Content) != 1 {
		t.Fatalf("expected 1 content item, got %+v", result.Content)
	}
	text, ok := result.Content[0].(*sdk.TextContent)
	if !ok {
		t.Fatalf("unexpected content: %v", result.Content[0])
	}
	return text.Text
}

func TestACallTranslatesTheTextAndStructuredAnswerOfTheHost(t *testing.T) {
	t.Parallel()

	result := callTool(t, answer{response: &tools.CallResponse{Result: &tools.CallResult{Text: "note content here", Structured: []byte(`{"found":true}`)}}})

	if result.IsError {
		t.Error("expected IsError false")
	}
	if got := contentText(t, result); got != "note content here" {
		t.Errorf("content text = %q", got)
	}
	structured, err := json.Marshal(result.StructuredContent)
	if err != nil || string(structured) != `{"found":true}` {
		t.Errorf("structured content = %s (%v)", structured, err)
	}
}

func TestACallMarksADeniedResultAsError(t *testing.T) {
	t.Parallel()

	result := callTool(t, answer{response: &tools.CallResponse{Result: &tools.CallResult{Text: "permission denied to note", IsError: true}}})

	if !result.IsError || result.StructuredContent != nil {
		t.Errorf("expected an error result without structured content, got %+v", result)
	}
}

func TestACallOfAStructuredOnlyResultFallsBackToTheStructuredText(t *testing.T) {
	t.Parallel()

	result := callTool(t, answer{response: &tools.CallResponse{Result: &tools.CallResult{Structured: []byte("1")}}})

	if got := contentText(t, result); got != "1" {
		t.Errorf("fallback text = %q, want 1", got)
	}
}

func TestACallOfAnEmptyResultAnswersNoContent(t *testing.T) {
	t.Parallel()

	result := callTool(t, answer{response: &tools.CallResponse{Result: nil}})

	if result.IsError || len(result.Content) != 0 {
		t.Errorf("expected an empty non-error result, got %+v", result)
	}
}

func TestACallTranslatesTheCodesTheHostRefusesWith(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		code tools.ErrorCode
		want string
	}{
		"unknown tool":  {tools.ErrorCodeUnknownTool, "unknown tool: note_read"},
		"bad arguments": {tools.ErrorCodeBadArguments, "invalid tool arguments"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			result := callTool(t, answer{response: &tools.CallResponse{Error: c.code}})
			if !result.IsError || contentText(t, result) != c.want {
				t.Errorf("answered %+v, want the error result %q", result, c.want)
			}
		})
	}
}

func TestACallThatTheHostCannotCarryOutFails(t *testing.T) {
	t.Parallel()
	server := New()
	boom := errors.New("connection reset")
	server.Add(&tools.ToolInfo{Name: "note_read", InputSchema: []byte(`{"type":"object"}`)}, answer{err: boom}.call)

	result, err := connect(t, server).CallTool(t.Context(), &sdk.CallToolParams{Name: "note_read"})

	if err == nil && (result == nil || !result.IsError) {
		t.Fatalf("expected a failure, got %+v", result)
	}
}
