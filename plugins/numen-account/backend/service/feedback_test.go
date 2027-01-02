package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
)

// feedbackStand is a feedback service on the loopback that answers in the JSON of Connect.
type feedbackStand struct {
	headers []http.Header
	paths   []string
	status  int
	answer  string
}

func (s *feedbackStand) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.headers, s.paths = append(s.headers, r.Header), append(s.paths, r.URL.Path)
	w.Header().Set("Content-Type", "application/proto")
	if s.status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(s.status)
	}
	_, _ = w.Write([]byte(s.answer))
}

// startFeedback links the plugin to a host that answers nothing, so a call that asks for the identity fails.
func startFeedback(t *testing.T, stand *feedbackStand) http.Handler {
	t.Helper()
	listening := httptest.NewServer(stand)
	t.Cleanup(listening.Close)
	t.Setenv("NUMEN_FEEDBACK_SERVER", listening.URL)
	app := NewApp()
	vars := map[string]string{hostcall.HostPortEnv: "1", hostcall.PluginTokenEnv: "account-token", cache.EnvDataDir: t.TempDir()}
	handler, err := server.NewLinkedHandler(vars, app.Mount)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.runtime.stop)
	return handler
}

func sendFeedback(ctx context.Context, handler http.Handler) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/md.numen.account/SendFeedback", strings.NewReader(`{"id":"item-1","topic":"chat","rating":"down","comment":"wrong"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer account-token")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestFeedbackIsSentWithoutAnAccountServerAnIdentityOrASession(t *testing.T) {
	stand := &feedbackStand{}
	answer := sendFeedback(t.Context(), startFeedback(t, stand))

	if answer.Code != http.StatusOK {
		t.Fatalf("SendFeedback = %d %s, want 200", answer.Code, answer.Body)
	}
	if len(stand.paths) != 1 || stand.paths[0] != "/numen.account.v1.FeedbackService/SendFeedback" {
		t.Errorf("the feedback service got %v, want one SendFeedback", stand.paths)
	}
	if len(stand.headers) == 1 && stand.headers[0].Get("Authorization") != "" {
		t.Error("the feedback carries a session")
	}
}

func TestSendFeedbackReturnsNotTakenForARateLimit(t *testing.T) {
	stand := &feedbackStand{status: http.StatusTooManyRequests, answer: rateLimited}
	answer := sendFeedback(t.Context(), startFeedback(t, stand))

	var failure struct{ Code, Message string }
	if err := json.Unmarshal(answer.Body.Bytes(), &failure); err != nil {
		t.Fatalf("read %s: %v", answer.Body, err)
	}
	if answer.Code == http.StatusOK || failure.Message != "error.feedbackNotTaken" {
		t.Errorf("SendFeedback = %d %+v, want error.feedbackNotTaken", answer.Code, failure)
	}
}

// rateLimited is the refusal of Connect with a RateLimited detail of 30 seconds.
const rateLimited = `{"code":"resource_exhausted","message":"no more feedback is taken",` +
	`"details":[{"type":"numen.account.v1.RateLimited","value":"CB4"}]}`
