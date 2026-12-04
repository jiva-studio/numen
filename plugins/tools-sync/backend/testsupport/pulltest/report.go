package pulltest

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/report"
)

// ReadUnsaved reports the files the host did not write and returns their paths.
func (w *World) ReadUnsaved(t *testing.T) []string {
	t.Helper()
	if err := w.Report.ReportUnsaved(t.Context()); err != nil {
		t.Fatal(err)
	}
	return w.readDetail(healthkey.Create(report.KeyUnsaved, string(Vault)))
}

// ReadJumps reports the files whose version the history does not explain and returns them.
func (w *World) ReadJumps(t *testing.T) []string {
	t.Helper()
	if err := w.Report.ReportJumps(t.Context()); err != nil {
		t.Fatal(err)
	}
	return w.readDetail(healthkey.Create(report.KeyVersionJump, string(Vault)))
}

// ReadRollback reports the rollbacks and returns the first file, or "" when there is none.
func (w *World) ReadRollback(t *testing.T) string {
	t.Helper()
	if err := w.Report.ReportRollbacks(t.Context()); err != nil {
		t.Fatal(err)
	}
	return w.Health.Reported[report.KeyRollback].Detail
}

func (w *World) readDetail(key string) []string {
	item, isReported := w.Health.Reported[key]
	if !isReported {
		return nil
	}
	return strings.Split(item.Detail, ", ")
}
