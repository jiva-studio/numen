package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

type logRecord struct {
	Level      string            `json:"level"`
	Message    string            `json:"message"`
	Properties map[string]string `json:"properties"`
}

func readLogRecords(t *testing.T, logsDir string) []logRecord {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(logsDir, "numen-*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("log files = %v, %v; want one", files, err)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var records []logRecord
	for line := range strings.Lines(string(raw)) {
		var rec logRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		records = append(records, rec)
	}
	return records
}

func TestReportShutdownWritesTheFaultToStandardErrorAndTheLog(t *testing.T) {
	dir := t.TempDir()
	cfg := container.Config{Paths: container.Paths{IndexPath: filepath.Join(dir, "index.db")}}
	var stderr strings.Builder

	reportShutdown(&stderr, cfg, container.NewResources(), "plugins", "Numen could not stop its plugins")(errors.New("agents-claude did not stop in 30 s"))

	if got, want := stderr.String(), "numen-notes: plugins: agents-claude did not stop in 30 s\n"; got != want {
		t.Errorf("standard error = %q, want %q", got, want)
	}
	records := readLogRecords(t, filepath.Join(dir, "logs"))
	if len(records) != 1 {
		t.Fatalf("records = %+v, want one", records)
	}
	if rec := records[0]; rec.Level != "error" || rec.Message != "Numen could not stop its plugins" || rec.Properties["error"] != "agents-claude did not stop in 30 s" {
		t.Errorf("record = %+v", rec)
	}
}
