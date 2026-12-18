package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestSettingsResponseEscapesMarkupInJSON(t *testing.T) {
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	upstream := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"settingsJson":"notes < draft >"}`)); err != nil {
			t.Fatal(err)
		}
	})
	out := httptest.NewRecorder()
	serveNarrowed(out, req, upstream, &v1.GetSettingsResponse{}, func(*v1.GetSettingsResponse) error { return nil })

	if out.Code != http.StatusOK || out.Header().Get("Content-Type") != "application/json" ||
		out.Header().Get("X-Content-Type-Options") != "nosniff" || strings.Contains(out.Body.String(), "<") {
		t.Errorf("settings response = %d %v %q", out.Code, out.Header(), out.Body)
	}
}

func TestSettingsResponseRejectsUnexpectedContentType(t *testing.T) {
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	upstream := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusForbidden)
		if _, err := w.Write([]byte("a response from the upstream handler")); err != nil {
			t.Fatal(err)
		}
	})
	out := httptest.NewRecorder()
	serveNarrowed(out, req, upstream, &v1.GetSettingsResponse{}, func(*v1.GetSettingsResponse) error { return nil })

	if out.Code != http.StatusBadGateway || strings.Contains(out.Body.String(), "upstream handler") {
		t.Errorf("settings response = %d %q", out.Code, out.Body)
	}
}
