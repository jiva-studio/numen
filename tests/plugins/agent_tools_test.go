package plugins

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	mcpServerPlugin = "agents-mcp-server"
	mcpToken        = "garden-token-4417"
)

// agent calls the tools of the plugins of a core through agents-mcp-server, as a program outside Numen does.
type agent struct {
	session *sdk.ClientSession
}

type bearerTransport struct{}

func (bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Set("Authorization", "Bearer "+mcpToken)
	return http.DefaultTransport.RoundTrip(request)
}

func startAgent(t *testing.T, toolPlugin string, notes map[string]string, others ...string) (*core, *agent) {
	t.Helper()
	port := findFreePort(t)
	enabled := map[string]map[string]any{mcpServerPlugin: {"port": port, "token": mcpToken}, toolPlugin: nil}
	for _, one := range others {
		enabled[one] = nil
	}
	c := startCore(t, notes, enabled)
	client := sdk.NewClient(&sdk.Implementation{Name: "plugin-tests", Version: "1"}, nil)
	session, err := client.Connect(context.WithoutCancel(t.Context()), &sdk.StreamableClientTransport{
		Endpoint:             "http://127.0.0.1:" + strconv.Itoa(port) + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerTransport{}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect to %s: %v", mcpServerPlugin, err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("close the MCP session: %v", err)
		}
	})
	return c, &agent{session: session}
}

func findFreePort(t *testing.T) int {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address, isTCP := listener.Addr().(*net.TCPAddr)
	if err := listener.Close(); err != nil || !isTCP {
		t.Fatalf("release the port of %s: %v", listener.Addr(), err)
	}
	return address.Port
}

func (a *agent) callTool(t *testing.T, name string, arguments, output any) {
	t.Helper()
	text, isError := a.requestTool(t, name, arguments)
	if isError {
		t.Fatalf("%s returned the error %q", name, text)
	}
	if err := json.Unmarshal([]byte(text), output); err != nil {
		t.Fatalf("%s returned %q: %v", name, text, err)
	}
}

func (a *agent) callToolForError(t *testing.T, name string, arguments any) string {
	t.Helper()
	text, isError := a.requestTool(t, name, arguments)
	if !isError {
		t.Fatalf("%s returned %q, want an error", name, text)
	}
	return text
}

func (a *agent) requestTool(t *testing.T, name string, arguments any) (text string, isError bool) {
	t.Helper()
	result, err := a.session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(result.Content) == 0 {
		t.Fatalf("%s returned no content", name)
	}
	content, isText := result.Content[0].(*sdk.TextContent)
	if !isText {
		t.Fatalf("%s returned %T, want text", name, result.Content[0])
	}
	return content.Text, result.IsError
}
