package mcpendpoint

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const initializeBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":` +
	`{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"orchard","version":"1"}}}`

func TestTheTokenRequiresTheBearerScheme(t *testing.T) {
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", nil)
	request.Header.Set("Authorization", "token")
	response := httptest.NewRecorder()
	requireToken("token", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the request reached the tool handler")
	})).ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", response.Code)
	}
}

func serveOriginEndpoint(t *testing.T) *Endpoint {
	t.Helper()
	served, err := serve(t.Context(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := served.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	return served
}

func postInitialize(t *testing.T, served *Endpoint, token string, origins ...string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, served.url, strings.NewReader(initializeBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for _, origin := range origins {
		req.Header.Add("Origin", origin)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, res.Body); err != nil {
		t.Error(err)
	}
	if err := res.Body.Close(); err != nil {
		t.Error(err)
	}
	if res.StatusCode == http.StatusUnauthorized && res.Header.Get("WWW-Authenticate") != `Bearer realm="numen"` {
		t.Errorf("WWW-Authenticate = %q, want Bearer realm=\"numen\"", res.Header.Get("WWW-Authenticate"))
	}
	return res.StatusCode
}

func TestARequestFromAnOriginOutsideTheMachineGets403FromTheEndpoint(t *testing.T) {
	served := serveOriginEndpoint(t)

	for _, origin := range []string{
		"null",
		"http://example.com",
		"https://example.com:3333",
		"http://127.0.0.1.example.com",
		"http://localhost.example.com",
		"http://192.168.1.20:3333",
		"ftp://localhost",
		"localhost",
		"://bad-url",
	} {
		if status := postInitialize(t, served, served.token, origin); status != http.StatusForbidden {
			t.Errorf("an initialize with the token from the origin %s returned %d, want 403", origin, status)
		}
		if status := postInitialize(t, served, "", origin); status != http.StatusForbidden {
			t.Errorf("an initialize without the token from the origin %s returned %d, want 403", origin, status)
		}
	}
}

func TestARequestWithTwoOriginsGets403FromTheEndpoint(t *testing.T) {
	served := serveOriginEndpoint(t)

	if status := postInitialize(t, served, served.token, "http://localhost", "http://127.0.0.1"); status != http.StatusForbidden {
		t.Errorf("an initialize with the token and two origins returned %d, want 403", status)
	}
}

func TestARequestFromALoopbackOriginOrNoOriginIsCheckedForTheTokenOnly(t *testing.T) {
	served := serveOriginEndpoint(t)

	for _, origins := range [][]string{
		nil,
		{"http://localhost"},
		{"http://localhost:5173"},
		{"https://localhost:8443"},
		{"http://127.0.0.1:5173"},
		{"http://127.8.9.10"},
		{"http://[::1]:3333"},
	} {
		if status := postInitialize(t, served, served.token, origins...); status != http.StatusOK {
			t.Errorf("an initialize with the token from the origins %v returned %d, want 200", origins, status)
		}
		if status := postInitialize(t, served, "", origins...); status != http.StatusUnauthorized {
			t.Errorf("an initialize without the token from the origins %v returned %d, want 401", origins, status)
		}
		if status := postInitialize(t, served, "another", origins...); status != http.StatusUnauthorized {
			t.Errorf("an initialize with another token from the origins %v returned %d, want 401", origins, status)
		}
	}
}
