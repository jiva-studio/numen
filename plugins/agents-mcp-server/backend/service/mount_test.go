package service

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const mountMCPToken = "configured-token"

func getServerPort(t *testing.T, rawURL string) string {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		t.Fatal(err)
	}
	return port
}

// serveHost serves PluginToolService over h on a loopback port and returns the port.
func serveHost(t *testing.T, h toolstest.ServiceHandler) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(toolstest.NewServiceHandler(h))
	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)
	return getServerPort(t, served.URL)
}

func countHostRequests(h *standInHost) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.headers)
}

// unansweringHost is a host whose tools service takes a ListTools request and does not answer it until
// the caller gives up or the test ends.
type unansweringHost struct {
	standInHost
	release chan struct{}
}

func (h *unansweringHost) ListTools(ctx context.Context, header http.Header) (tools.ToolList, error) {
	h.record(header, nil)
	select {
	case <-ctx.Done():
		return tools.ToolList{}, ctx.Err()
	case <-h.release:
		return tools.ToolList{}, nil
	}
}

// listToolNames connects an MCP client to the listener of the served plugin and returns the names of the
// tools it is offered.
func listToolNames(t *testing.T, stdout *lockedBuffer) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	mcpURL := "http://127.0.0.1:" + strconv.Itoa(waitForMCPListenerPort(t, stdout)) + "/mcp"
	session := connectStreamableClient(ctx, t, mcpURL, mountMCPToken)
	defer closeAndCheck(t, session)
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func TestConfigureReturnsWhileTheHostToolsDoNotAnswer(t *testing.T) {
	t.Setenv("NUMEN_HOST_PORT", "")
	t.Setenv("NUMEN_PLUGIN_TOKEN", "")
	host := &unansweringHost{release: make(chan struct{})}
	hostPort := serveHost(t, host)
	t.Cleanup(func() { close(host.release) })
	s := server.New()
	if err := Mount(s); err != nil {
		t.Fatalf("Mount failed: %v", err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, err := s.Lifecycle().ApplyConfig(ctx, map[string]string{
		"token":              mountMCPToken,
		"NUMEN_HOST_PORT":    hostPort,
		"NUMEN_PLUGIN_TOKEN": "plugin-token",
	}); err != nil {
		t.Fatalf("configure failed: %v", err)
	}

	if ctx.Err() != nil {
		t.Error("Configure returned only when the time of the call ran out")
	}
	if got := countHostRequests(&host.standInHost); got != 0 {
		t.Errorf("Configure asked the host for its tools %d times, want none", got)
	}
}

func TestAClientIsOfferedTheToolsOfTheHostThatConfigureNames(t *testing.T) {
	host := &standInHost{}
	hostPort := serveHost(t, host)
	s, stdout := serveMounted(t)

	if _, err := s.Lifecycle().ApplyConfig(t.Context(), map[string]string{
		"token":              mountMCPToken,
		"NUMEN_HOST_PORT":    hostPort,
		"NUMEN_PLUGIN_TOKEN": "plugin-token",
	}); err != nil {
		t.Fatalf("configure failed: %v", err)
	}
	if got := countHostRequests(host); got != 0 {
		t.Errorf("Configure asked the host for its tools %d times, want none", got)
	}

	if names := listToolNames(t, stdout); !slices.Contains(names, "note_read") {
		t.Errorf("the client was offered %v, want note_read of the host", names)
	}
}

func TestConfigureWithoutAHostTakesTheHostOfTheEnvironment(t *testing.T) {
	host := &standInHost{}
	hostPort := serveHost(t, host)
	s, stdout := serveMounted(t)
	configureToken(t, s, mountMCPToken)

	t.Setenv("NUMEN_HOST_PORT", hostPort)
	configureToken(t, s, mountMCPToken)
	if got := countHostRequests(host); got != 0 {
		t.Errorf("Configure asked the host for its tools %d times, want none", got)
	}

	if names := listToolNames(t, stdout); !slices.Contains(names, "note_read") {
		t.Errorf("the client was offered %v, want note_read of the host of the environment", names)
	}
}

func TestConfigureNamingAnUnreachableHostKeepsTheHostOfTheEnvironment(t *testing.T) {
	host := &standInHost{}
	hostPort := serveHost(t, host)
	s, stdout := serveMountedWithHost(t, hostPort)

	if _, err := s.Lifecycle().ApplyConfig(t.Context(), map[string]string{
		"token":           mountMCPToken,
		"NUMEN_HOST_PORT": "1",
	}); err != nil {
		t.Fatalf("configure failed: %v", err)
	}
	if got := countHostRequests(host); got != 1 {
		t.Errorf("the host was asked for its tools %d times by the mount and Configure, want once by the mount", got)
	}

	if names := listToolNames(t, stdout); !slices.Contains(names, "note_read") {
		t.Errorf("the client was offered %v, want note_read of the host of the environment", names)
	}
}

func TestMountReturnsErrorWhenListenerIsAlreadyOpen(t *testing.T) {
	t.Parallel()

	s := server.New()
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := s.OpenListener("mcp"); err != nil {
		t.Fatalf("OpenListener failed: %v", err)
	}
	if err := Mount(s); err == nil {
		t.Fatal("expected Mount to fail when the mcp listener is already open")
	}
}

func TestMountedHandlerRequiresTheToken(t *testing.T) {
	t.Parallel()

	handler, err := servertest.NewHandler(map[string]string{
		"NUMEN_PLUGIN_TOKEN": "secret-plugin-token",
	}, Mount)
	if err != nil {
		t.Fatalf("NewHandler failed: %v", err)
	}
	if handler == nil {
		t.Fatal("expected non-nil handler")
	}

	paths := []string{
		"/mcp",
		"/mcp/sub",
		"/md.numen.agents.mcp.server/sub",
	}
	for _, path := range paths {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("path %s: expected 401, got %d", path, rec.Code)
		}
	}
}

func TestStreamableHTTPEndpoint(t *testing.T) {
	t.Parallel()

	hostClient := &fakeToolClient{
		tools: []*tools.ToolInfo{
			{
				Name:        "stream_tool",
				Title:       "Stream Tool",
				Description: "Tool tested over Streamable HTTP",
				InputSchema: []byte(`{"type":"object"}`),
			},
		},
		callResp: &tools.CallResponse{
			Result: &tools.CallResult{
				Text: "streamable response",
			},
		},
	}

	cfg := Config{Token: "stream-token"}

	srv, err := NewServer(cfg, hostClient)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	httpURL := serveOnLoopback(t, srv)
	defer func() {
		if err := srv.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()

	authClient := &http.Client{
		Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			req.Header.Set("Authorization", "Bearer stream-token")
			return http.DefaultTransport.RoundTrip(req)
		}),
	}

	clientTransport := &sdk.StreamableClientTransport{
		Endpoint:             httpURL,
		HTTPClient:           authClient,
		DisableStandaloneSSE: true,
	}

	mcpClient := sdk.NewClient(&sdk.Implementation{Name: "stream-client", Version: "1.0.0"}, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	session, err := mcpClient.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("mcpClient.Connect over Streamable HTTP failed: %v", err)
	}
	defer closeAndCheck(t, session)

	verifyStreamableToolCall(ctx, t, session)
}

func verifyStreamableToolCall(ctx context.Context, t *testing.T, session *sdk.ClientSession) {
	t.Helper()

	listResult, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	if len(listResult.Tools) != 1 || listResult.Tools[0].Name != "stream_tool" {
		t.Fatalf("unexpected tools: %+v", listResult.Tools)
	}

	callResult, err := session.CallTool(ctx, &sdk.CallToolParams{
		Name: "stream_tool",
	})
	if err != nil {
		t.Fatalf("CallTool failed: %v", err)
	}
	if callResult.IsError || len(callResult.Content) == 0 {
		t.Fatal("expected successful tool call with content")
	}
	text, ok := callResult.Content[0].(*sdk.TextContent)
	if !ok || text.Text != "streamable response" {
		t.Fatalf("unexpected content: %v", callResult.Content[0])
	}
}
