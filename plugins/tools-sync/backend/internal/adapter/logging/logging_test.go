package logging_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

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
