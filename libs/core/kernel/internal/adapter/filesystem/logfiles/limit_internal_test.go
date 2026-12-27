package logfiles

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

func TestTheLimitRecordIsFoundAtTheEndOfAShortFile(t *testing.T) {
	limit, err := encodeLine(logs.Entry{Level: logs.LevelWarning, Source: logs.SourceCore, Message: LimitReachedMessage})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "limit.jsonl")
	if err := os.WriteFile(path, append([]byte("{\"message\":\"first\"}\n"), limit...), 0o600); err != nil {
		t.Fatal(err)
	}

	if isLast, err := isLimitRecordLast(path); err != nil || !isLast {
		t.Errorf("isLimitRecordLast = %v, %v, want true", isLast, err)
	}
}

func TestAMissingLogFileHasNoReadableLimitRecord(t *testing.T) {
	if _, err := isLimitRecordLast(filepath.Join(t.TempDir(), "missing.jsonl")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("isLimitRecordLast = %v, want fs.ErrNotExist", err)
	}
}
