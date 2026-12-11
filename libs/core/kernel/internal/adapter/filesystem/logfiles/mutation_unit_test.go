package logfiles

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

func TestLogFilesEdgeCasesAndHelpers(t *testing.T) {
	day := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	// Nil and empty dir discard safely.
	var nilFiles *Files
	if written, err := nilFiles.WriteEntry(logs.Entry{Message: "x"}); err != nil || written {
		t.Errorf("nilFiles.WriteEntry = (%v, %v), want (false, nil)", written, err)
	}
	if got, err := nilFiles.ReadRecent(day, 10); err != nil || got != nil {
		t.Errorf("nilFiles.ReadRecent = (%v, %v)", got, err)
	}
	emptyStore := NewBesideIndex("")
	if emptyStore.dir != "" {
		t.Errorf("NewBesideIndex('') dir = %q, want empty", emptyStore.dir)
	}
	beside := NewBesideIndex(filepath.Join("/tmp", "idx", "index.db"))
	if beside.dir != filepath.Join("/tmp", "idx", "logs") {
		t.Errorf("NewBesideIndex dir = %q", beside.dir)
	}

	dir := t.TempDir()
	store := NewFiles(dir)

	// ReadRecent with limit <= 0 or missing file returns nil, nil.
	if got, err := store.ReadRecent(day, 0); err != nil || got != nil {
		t.Errorf("ReadRecent(0) = (%v, %v)", got, err)
	}
	if got, err := store.ReadRecent(day, 5); err != nil || got != nil {
		t.Errorf("ReadRecent(missing) = (%v, %v)", got, err)
	}

	// parseFileNameDate boundaries.
	if _, ok := parseFileNameDate("other-2026-12-04.jsonl"); ok {
		t.Error("parseFileNameDate(wrong prefix) = true")
	}
	if _, ok := parseFileNameDate("numen-2026-12-04.txt"); ok {
		t.Error("parseFileNameDate(wrong suffix) = true")
	}
	if _, ok := parseFileNameDate("numen-not-a-date.jsonl"); ok {
		t.Error("parseFileNameDate(bad date) = true")
	}
	if parsed, ok := parseFileNameDate("numen-2026-12-04.jsonl"); !ok || parsed.Year() != 2026 {
		t.Errorf("parseFileNameDate(valid) = (%v, %v)", parsed, ok)
	}

	// Prune old files while keeping exact cutoff day, non-matching files, and directories.
	oldFile := filepath.Join(dir, "numen-2026-10-01.jsonl")
	cutoffFile := filepath.Join(dir, "numen-2026-11-04.jsonl") // exactly 30 days before Dec 4 -> kept
	unrelated := filepath.Join(dir, "notes.txt")
	subDir := filepath.Join(dir, "numen-2020-01-01.jsonl")
	if err := os.WriteFile(oldFile, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cutoffFile, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unrelated, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(subDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Write entries with JSON and plain string properties.
	for i, msg := range []string{"first", "second", "third"} {
		written, err := store.WriteEntry(logs.Entry{
			Time:       day.Add(time.Duration(i) * time.Second),
			Level:      logs.LevelInfo,
			Source:     logs.SourceCore,
			Message:    msg,
			Properties: map[string]string{"num": "42", "plain": "hello world"},
		})
		if err != nil || !written {
			t.Fatalf("WriteEntry(%s) = (%v, %v), want (true, nil)", msg, written, err)
		}
	}

	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Error("expired log file should have been pruned")
	}
	if _, err := os.Stat(cutoffFile); err != nil {
		t.Errorf("cutoff day file should be kept: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Errorf("unrelated file should be kept: %v", err)
	}
	if _, err := os.Stat(subDir); err != nil {
		t.Errorf("subdirectory should be kept: %v", err)
	}

	// ReadRecent with limit < total returns only the last N entries.
	recent, err := store.ReadRecent(day, 2)
	if err != nil {
		t.Fatalf("ReadRecent: %v", err)
	}
	if len(recent) != 2 || recent[0].Message != "second" || recent[1].Message != "third" {
		t.Errorf("ReadRecent(2) = %+v, want [second, third]", recent)
	}
	if recent[0].Properties["num"] != "42" || recent[0].Properties["plain"] != `"hello world"` {
		t.Errorf("Properties = %+v", recent[0].Properties)
	}

	// decodeRecentLines skips blank lines, invalid JSON, and invalid timestamps.
	raw := []byte("\n  \nnot-json\n{\"time\":\"bad\",\"message\":\"x\"}\n{\"time\":\"2026-12-04T10:00:00Z\",\"level\":\"warn\",\"source\":\"core\",\"message\":\"ok\"}\n")
	decoded := decodeRecentLines(raw, 5)
	if len(decoded) != 1 || decoded[0].Message != "ok" || decoded[0].Level != logs.LevelWarning {
		t.Errorf("decodeRecentLines = %+v", decoded)
	}

	// isLimitRecordLast detects limit record at end of file.
	limitFile := filepath.Join(dir, "limit.jsonl")
	limitLine, err := encodeLine(logs.Entry{Time: day, Level: logs.LevelWarning, Source: logs.SourceCore, Message: LimitReachedMessage})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(limitFile, append([]byte("{\"message\":\"first\"}\n"), limitLine...), 0o600); err != nil {
		t.Fatal(err)
	}
	if marked, err := isLimitRecordLast(limitFile); err != nil || !marked {
		t.Errorf("isLimitRecordLast(limitFile) = (%v, %v), want (true, nil)", marked, err)
	}
	if _, err := isLimitRecordLast(filepath.Join(dir, "missing.jsonl")); err == nil {
		t.Error("isLimitRecordLast(missing) = nil error, want error")
	}
}
