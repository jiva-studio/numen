package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func TestFileTextFilterReadsTheCommandWithOuterBearerWhitespace(t *testing.T) {
	const token = "test-token"
	body := strings.NewReader(`{"command":"app:file.createText"}`)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, numenv1connect.CommandServiceRunPluginCommandProcedure, body)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "\u00a0Bearer "+token+"\u00a0")
	request.ContentLength = -1
	next := http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.ContentLength < 0 {
			t.Error("the file command filter did not restore the body length")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	answer := httptest.NewRecorder()

	limitFileTextCalls(token, "md.example.file-text", next).ServeHTTP(answer, request)

	if got := answer.Code; got != http.StatusNoContent {
		t.Errorf("response status = %d, want %d", got, http.StatusNoContent)
	}
}
