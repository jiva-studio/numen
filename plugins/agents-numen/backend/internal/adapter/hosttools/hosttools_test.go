package hosttools_test

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/internal/adapter/hosttools"
)

type fakeToolsClient struct {
	listing  tools.ToolList
	listErr  error
	response *tools.CallResponse
	callErr  error
	lastCall tools.Call
	calls    int
}

func (f *fakeToolsClient) ListTools(context.Context) (tools.ToolList, error) {
	return f.listing, f.listErr
}

func (f *fakeToolsClient) InvokeTool(_ context.Context, call tools.Call) (*tools.CallResponse, error) {
	f.calls++
	f.lastCall = call
	return f.response, f.callErr
}

// answeringHost lists one tool and keeps the bearer of the listing.
type answeringHost struct{ bearer string }

func (h *answeringHost) ListTools(_ context.Context, header http.Header) (tools.ToolList, error) {
	h.bearer = header.Get("Authorization")
	return tools.ToolList{Tools: []*tools.ToolInfo{{Name: "note_read", Description: "Read a note"}}}, nil
}

func (h *answeringHost) InvokeTool(context.Context, http.Header, tools.Call) (*tools.CallResponse, error) {
	return &tools.CallResponse{}, nil
}

func TestToolsFromAnEndpointAskTheHostThereWithTheTokenOfThePlugin(t *testing.T) {
	host := &answeringHost{}
	path, handler := toolstest.NewServiceHandler(host)
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)

	listed, err := hosttools.NewFromEndpoint(hostcall.Endpoint{BaseURL: web.URL, Token: "plugin-token"}).ListTools(t.Context())

	if err != nil || len(listed) != 1 || listed[0].Name != "note_read" {
		t.Fatalf("tools = %v, %v, want the one tool of the host", listed, err)
	}
	if host.bearer != "Bearer plugin-token" {
		t.Errorf("the host got the bearer %q, want the token of the plugin", host.bearer)
	}
}

func TestListToolsMapsSchemasAndErrors(t *testing.T) {
	sentinel := errors.New("rpc down")
	failing := hosttools.New(&fakeToolsClient{listErr: sentinel})
	if _, err := failing.ListTools(t.Context()); !errors.Is(err, sentinel) {
		t.Fatalf("ListTools error = %v, want wrapped %v", err, sentinel)
	}

	customSchema := `{"type":"object","properties":{"path":{"type":"string"}}}`
	client := &fakeToolsClient{
		listing: tools.ToolList{
			Tools: []*tools.ToolInfo{
				{
					Name:         "note_read",
					Title:        "Read Note",
					Description:  "Reads a note",
					InputSchema:  []byte(customSchema),
					Effect:       tools.ReadOnly,
					Instructions: []string{"Use for notes."},
				},
				{
					Name:        "note_write",
					Title:       "Write Note",
					Description: "Writes a note",
					InputSchema: nil,
					Effect:      tools.ReadWrite,
				},
			},
		},
	}

	got, err := hosttools.New(client).ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2", len(got))
	}
	if got[0].Name != "note_read" || got[0].Title != "Read Note" || !got[0].IsReadOnly ||
		string(got[0].Parameters) != customSchema || !reflect.DeepEqual(got[0].Instructions, []string{"Use for notes."}) {
		t.Errorf("got[0] = %+v", got[0])
	}
	if got[1].Name != "note_write" || got[1].IsReadOnly || string(got[1].Parameters) != `{"type":"object","properties":{}}` {
		t.Errorf("got[1] = %+v", got[1])
	}
}

func TestCallToolArgumentsAndErrors(t *testing.T) {
	client := &fakeToolsClient{
		response: &tools.CallResponse{Result: &tools.CallResult{Text: "ok"}},
	}
	ht := hosttools.New(client)
	scope := conversation.Scope{Context: map[string]string{"k": "v"}, VaultID: "v1", ConnectionID: "c1"}

	res := ht.CallTool(t.Context(), "note_read", "   ", scope)
	if res.IsError || res.Text != "ok" {
		t.Fatalf("empty args result = %+v, want ok", res)
	}
	if string(client.lastCall.Arguments) != `{}` || client.lastCall.VaultID != "v1" || client.lastCall.ConnectionID != "c1" || !maps.Equal(client.lastCall.Context, scope.Context) {
		t.Errorf("lastCall = %+v", client.lastCall)
	}

	badJSON := ht.CallTool(t.Context(), "note_read", "{bad", scope)
	if !badJSON.IsError || badJSON.Text != "error: the arguments are not JSON" {
		t.Errorf("bad JSON result = %+v", badJSON)
	}
	if client.calls != 1 {
		t.Errorf("client.calls = %d, want 1 (bad JSON must not invoke)", client.calls)
	}

	client.callErr = errors.New("transport failed")
	invokeErr := ht.CallTool(t.Context(), "note_read", `{}`, scope)
	if !invokeErr.IsError || invokeErr.Text != "error: transport failed" {
		t.Errorf("invoke err result = %+v", invokeErr)
	}
	client.callErr = nil

	cases := []struct {
		name     string
		response *tools.CallResponse
		want     conversation.ToolResult
	}{
		{
			name:     "unknown tool",
			response: &tools.CallResponse{Error: tools.ErrorCodeUnknownTool},
			want:     conversation.ToolResult{Text: `error: there is no tool "note_read"`, IsError: true},
		},
		{
			name:     "bad arguments",
			response: &tools.CallResponse{Error: tools.ErrorCodeBadArguments},
			want:     conversation.ToolResult{Text: "error: the arguments do not fit the tool", IsError: true},
		},
		{
			name:     "structured fallback when text empty",
			response: &tools.CallResponse{Result: &tools.CallResult{Structured: []byte(`{"id":1}`)}},
			want:     conversation.ToolResult{Text: `{"id":1}`, IsError: false},
		},
		{
			name:     "text preferred over structured",
			response: &tools.CallResponse{Result: &tools.CallResult{Text: "plain", Structured: []byte(`{"id":1}`)}},
			want:     conversation.ToolResult{Text: "plain", IsError: false},
		},
		{
			name:     "empty text and empty structured",
			response: &tools.CallResponse{Result: &tools.CallResult{}},
			want:     conversation.ToolResult{Text: "", IsError: false},
		},
		{
			name:     "tool error result",
			response: &tools.CallResponse{Result: &tools.CallResult{Text: "not found", IsError: true}},
			want:     conversation.ToolResult{Text: "error: not found", IsError: true},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client.response = tc.response
			got := ht.CallTool(t.Context(), "note_read", `{}`, scope)
			if got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
