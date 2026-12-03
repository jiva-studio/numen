package logging_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/logging"
)

func TestReportPassFailure_WritesAnErrorUnlessTheNextPassIsExpectedToSucceed(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	for _, tc := range []struct {
		err   error
		level string
	}{
		{errors.New("upload a blob: the storage answered 400 InvalidRequest: Missing required header for this request: Content-MD5"), "level=ERROR"},
		{fmt.Errorf("sign in: %w", session.ErrUnreachable), "level=WARN"},
		{fmt.Errorf("download a range: %w", transfer.ErrTransferStalled), "level=WARN"},
		{fmt.Errorf("reserve blobs: %w", context.DeadlineExceeded), "level=WARN"},
	} {
		log.Reset()

		logging.ReportPassFailure(t.Context(), "01M892VE222NEW2T7XSPBE68TF", tc.err)

		if !strings.Contains(log.String(), tc.level) || !strings.Contains(log.String(), "a pass over a vault failed") {
			t.Errorf("%v: log = %q, want %s", tc.err, log.String(), tc.level)
		}
	}
}

type recordedLine struct {
	message    string
	attributes map[string]string
}

// recorder is the log of the process as a test reads it: each line with its attributes.
type recorder struct {
	mu    sync.Mutex
	lines []recordedLine
}

func (r *recorder) Enabled(context.Context, slog.Level) bool { return true }

func (r *recorder) Handle(_ context.Context, record slog.Record) error {
	line := recordedLine{message: record.Message, attributes: map[string]string{}}
	record.Attrs(func(attribute slog.Attr) bool {
		line.attributes[attribute.Key] = attribute.Value.String()
		return true
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, line)
	return nil
}

func (r *recorder) WithAttrs([]slog.Attr) slog.Handler { return r }

func (r *recorder) WithGroup(string) slog.Handler { return r }

func (r *recorder) takeLast(t *testing.T) recordedLine {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.lines) == 0 {
		t.Fatal("nothing was logged")
	}
	return r.lines[len(r.lines)-1]
}

func startRecording(t *testing.T) *recorder {
	t.Helper()
	log := &recorder{mu: sync.Mutex{}, lines: nil}
	previous := slog.Default()
	slog.SetDefault(slog.New(log))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return log
}

// refuseCall answers one call of the catalog and one challenge the way the sync server refuses them: a Connect error
// in JSON with the id of the call in X-Request-Id.
func refuseCall(t *testing.T, status int, code, id string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-ID", id)
		w.WriteHeader(status)
		if _, err := w.Write([]byte(`{"code":"` + code + `","message":"refused"}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestReportPassFailure_WritesTheRequestIDOfTheRefusedCall(t *testing.T) {
	log := startRecording(t)

	logging.ReportPassFailure(t.Context(), "01M892VE222NEW2T7XSPBE68TF", getCatalogError(t, refuseCall(t, http.StatusNotFound, "not_found", "9c1e44b07a2d5f13")))

	if got := log.takeLast(t).attributes["request_id"]; got != "9c1e44b07a2d5f13" {
		t.Errorf("request_id = %q, want the id of the server", got)
	}
}

func TestReportPassFailure_WritesNoRequestIDWhenTheServerGaveNone(t *testing.T) {
	log := startRecording(t)

	logging.ReportPassFailure(t.Context(), "01M892VE222NEW2T7XSPBE68TF", errors.New("the folder is gone"))

	if got, ok := log.takeLast(t).attributes["request_id"]; ok {
		t.Errorf("request_id = %q, want none", got)
	}
}

func TestReportSignInFailure_WritesTheRequestIDOfTheRefusedSignIn(t *testing.T) {
	log := startRecording(t)

	logging.ReportSignInFailure(t.Context(), getChallengeError(t, refuseCall(t, http.StatusUnauthorized, "unauthenticated", "41aa0c9e2b7d3f60")))

	line := log.takeLast(t)
	if line.message != "a sign-in failed" || line.attributes["request_id"] != "41aa0c9e2b7d3f60" {
		t.Errorf("line = %+v, want the failed sign-in with the id of the server", line)
	}
}

func getCatalogError(t *testing.T, address string) error {
	t.Helper()
	_, err := syncclient.NewCatalogClient(address, &http.Client{}, func() string { return "token" }).GetCatalog(t.Context(), 0)
	return fmt.Errorf("pull: %w", err)
}

func getChallengeError(t *testing.T, address string) error {
	t.Helper()
	_, err := syncclient.NewSignInClient(address, &http.Client{}, getNoon).GetChallenge(t.Context(), make([]byte, 32))
	return err
}

func getNoon() time.Time { return time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC) }
