package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func checkCORSHeaders(t *testing.T, head http.Header) {
	t.Helper()
	if got := head.Get("Access-Control-Allow-Origin"); got != Page {
		t.Errorf("Allow-Origin = %q, want %q", got, Page)
	}
	if got := head.Get("Access-Control-Allow-Methods"); got != "POST, GET, OPTIONS" {
		t.Errorf("Allow-Methods = %q", got)
	}
	if got := head.Get("Access-Control-Max-Age"); got != "86400" {
		t.Errorf("Max-Age = %q", got)
	}
	for name, wanted := range map[string][]string{
		"Access-Control-Allow-Headers": {
			"Content-Type", "Connect-Protocol-Version", "Connect-Timeout-Ms",
			"Connect-Accept-Encoding", "Connect-Content-Encoding", "X-User-Agent",
			"Numen-Vault",
		},
		"Access-Control-Expose-Headers": {
			"Connect-Content-Encoding", "Connect-Accept-Encoding",
			"Grpc-Status", "Grpc-Message", "Grpc-Status-Details-Bin",
		},
	} {
		items := map[string]bool{}
		for one := range strings.SplitSeq(head.Get(name), ", ") {
			items[one] = true
		}
		for _, one := range wanted {
			if !items[one] {
				t.Errorf("%s = %q, missing %s", name, head.Get(name), one)
			}
		}
	}
}

func TestAllowOriginAnswersAPreflightWithTheRulesAndNoBody(t *testing.T) {
	reached := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })
	res := httptest.NewRecorder()
	allowOrigin(Page, next).ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), http.MethodOptions, "/numen.v1.NoteService/CreateNote", nil))

	if res.Code != http.StatusNoContent {
		t.Errorf("a preflight was answered %d, want %d", res.Code, http.StatusNoContent)
	}
	if reached {
		t.Error("a preflight reached the service")
	}
	checkCORSHeaders(t, res.Header())
}

func TestAllowOrigin_ForwardsRequestsWithHeaders(t *testing.T) {
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusTeapot)
	})
	res := httptest.NewRecorder()
	allowOrigin(Page, next).ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/numen.v1.NoteService/CreateNote", nil))

	if !reached || res.Code != http.StatusTeapot {
		t.Errorf("the ask did not reach the service: reached %v, answered %d", reached, res.Code)
	}
	checkCORSHeaders(t, res.Header())
}
