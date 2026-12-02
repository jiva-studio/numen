package mcpendpoint

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

func dialEndpoint(t *testing.T, served *Endpoint) net.Conn {
	t.Helper()
	address, err := url.Parse(served.url)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address.Host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Log(err)
		}
	})
	return conn
}

func waitFor(t *testing.T, isReady func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !isReady() {
		select {
		case <-deadline:
			t.Fatal("the endpoint did not reach the expected state")
		case <-time.After(time.Millisecond):
		}
	}
}

func TestCloseDoesNotWaitForAConnectionThatSentNoRequest(t *testing.T) {
	served, err := serve(t.Context(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dialEndpoint(t, served)
	waitFor(t, func() bool {
		served.statesMu.Lock()
		defer served.statesMu.Unlock()
		return len(served.states) > 0
	})

	closed := make(chan error, 1)
	go func() { closed <- served.Close(t.Context()) }()
	select {
	case err := <-closed:
		if err != nil {
			t.Errorf("close reported %v for a connection with no request", err)
		}
	case <-time.After(shutdownLimit / 2):
		t.Errorf("close took %v or longer", shutdownLimit/2)
	}
}

func TestCloseReportsAnInterruptedRequest(t *testing.T) {
	served, err := serve(t.Context(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	served.limit = 100 * time.Millisecond
	conn := dialEndpoint(t, served)
	if _, err := conn.Write([]byte("POST /mcp HTTP/1.1\r\nHost: stand-in\r\nContent-Length: 100\r\n\r\n{")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return served.getActiveCount() > 0 })

	if err := served.Close(t.Context()); err == nil {
		t.Error("close reported nothing for a request it cut")
	}
}

func TestTrackConnectionRemovesHijackedAndClosedConnections(t *testing.T) {
	served, err := serve(t.Context(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := served.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	if len(served.GetToken()) != tokenBytes*2 || served.GetURL() == "" {
		t.Errorf("token len = %d, url = %q", len(served.GetToken()), served.GetURL())
	}

	c1, c2 := net.Pipe()
	defer func() {
		if err := c1.Close(); err != nil {
			t.Error(err)
		}
		if err := c2.Close(); err != nil {
			t.Error(err)
		}
	}()

	served.trackConnection(c1, http.StateActive)
	if got := served.getActiveCount(); got != 1 {
		t.Errorf("active count = %d, want 1", got)
	}
	served.trackConnection(c1, http.StateHijacked)
	if got := served.getActiveCount(); got != 0 {
		t.Errorf("active count after hijack = %d, want 0", got)
	}
	served.trackConnection(c1, http.StateActive)
	served.trackConnection(c1, http.StateClosed)
	if got := served.getActiveCount(); got != 0 {
		t.Errorf("active count after close = %d, want 0", got)
	}
}

func TestServedToolsInvokeAndReportErrors(t *testing.T) {
	listed := []*tools.ToolInfo{
		{Name: "pond_read", Title: "Read pond", Effect: tools.ReadOnly, InputSchema: []byte(`{"type":"object"}`)},
		{Name: "pond_fail", Title: "Fail pond", Effect: tools.ReadOnly, InputSchema: []byte(`{"type":"object"}`)},
	}
	served, err := (Server{}).Serve(t.Context(), listed, func(_ context.Context, name string, args []byte) (*tools.CallResponse, error) {
		if name == "pond_fail" {
			return nil, errors.New("tool broke")
		}
		return &tools.CallResponse{Result: &tools.CallResult{Text: "got:" + string(args)}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := served.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()

	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.Header.Set("Authorization", "Bearer "+served.GetToken())
		return http.DefaultTransport.RoundTrip(req)
	})}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).
		Connect(t.Context(), &sdk.StreamableClientTransport{Endpoint: served.GetURL(), HTTPClient: client, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	}()

	okRes, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "pond_read", Arguments: map[string]any{"k": "v"}})
	if err != nil || okRes.IsError || len(okRes.Content) != 1 || getFirstText(okRes.Content) != `got:{"k":"v"}` {
		t.Errorf("pond_read = %+v, %v", okRes, err)
	}
	failRes, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "pond_fail"})
	if err != nil || !failRes.IsError || len(failRes.Content) != 1 || getFirstText(failRes.Content) != "tool broke" {
		t.Errorf("pond_fail = %+v, %v", failRes, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestConstantsStatesAuthAndSchemaEdges(t *testing.T) {
	if shutdownLimit != 2*time.Second || shutdownPoll != 10*time.Millisecond || tokenBytes != 32 {
		t.Fatalf("constants = (%v, %v, %d)", shutdownLimit, shutdownPoll, tokenBytes)
	}
	served, err := serve(t.Context(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := served.Close(context.WithoutCancel(t.Context())); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if served.server.ReadHeaderTimeout != 10*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 10s", served.server.ReadHeaderTimeout)
	}

	// Verify trackConnection deletes from states map on both Closed and Hijacked.
	c1, c2 := net.Pipe()
	t.Cleanup(func() {
		if err := errors.Join(c1.Close(), c2.Close()); err != nil {
			t.Log(err)
		}
	})
	served.trackConnection(c1, http.StateNew)
	served.trackConnection(c1, http.StateClosed)
	served.statesMu.Lock()
	afterClosed := len(served.states)
	served.statesMu.Unlock()
	if afterClosed != 0 {
		t.Errorf("states after StateClosed = %d, want 0", afterClosed)
	}
	served.trackConnection(c1, http.StateNew)
	served.trackConnection(c1, http.StateHijacked)
	served.statesMu.Lock()
	afterHijacked := len(served.states)
	served.statesMu.Unlock()
	if afterHijacked != 0 {
		t.Errorf("states after StateHijacked = %d, want 0", afterHijacked)
	}

	// Raw token without "Bearer " prefix returns 401 with WWW-Authenticate header.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, served.GetURL(), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", served.GetToken())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if closeErr := resp.Body.Close(); closeErr != nil {
		t.Error(closeErr)
	}
	if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") != `Bearer realm="numen"` {
		t.Errorf("raw token auth = %d header=%q", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}

	// readResult with 1-byte structured payload, readObject, declareTool, isLoopbackOrigin.
	if res := readResult("t1", &tools.CallResponse{Result: &tools.CallResult{Structured: []byte("1")}}); res.StructuredContent == nil {
		t.Error("expected non-nil StructuredContent for 1-byte structured payload")
	}
	if _, ok := readObject([]byte("null")); ok {
		t.Error("readObject(null) = true")
	}
	if _, ok := readObject([]byte("{bad")); ok {
		t.Error("readObject({bad) = true")
	}
	if declared := declareTool(&tools.ToolInfo{Name: "t", OutputSchema: []byte("null")}); declared.OutputSchema != nil {
		t.Errorf("OutputSchema for null = %v", declared.OutputSchema)
	}
	if isLoopbackOrigin("http://not-an-ip") {
		t.Error("isLoopbackOrigin(http://not-an-ip) = true")
	}
}
