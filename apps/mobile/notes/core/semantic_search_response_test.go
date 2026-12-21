package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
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

func TestSearchSettingsFilterNarrowsTheReadWithOuterBearerWhitespace(t *testing.T) {
	const token = "test-token"
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, numenv1connect.SettingsServiceGetSettingsProcedure, nil)
	req.Header.Set("Authorization", "\u00a0Bearer "+token+"\u00a0")
	upstream := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"settingsJson":"{\"search\":{\"enabled\":true},\"other\":{\"enabled\":true}}"}`)); err != nil {
			t.Fatal(err)
		}
	})
	out := httptest.NewRecorder()

	limitSettingsCalls(newPhoneSettingKeys(phonePlugins{sync: "sync", agent: "agent", search: "search"}), token, upstream).ServeHTTP(out, req)

	body := out.Body.String()
	if out.Code != http.StatusOK || !strings.Contains(body, "search") || strings.Contains(body, "other") {
		t.Errorf("settings response = %d %q, want only search settings", out.Code, body)
	}
}
