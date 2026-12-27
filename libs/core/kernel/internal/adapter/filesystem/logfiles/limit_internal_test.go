package logfiles

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

func TestAMissingLogFileHasNoReadableLimitRecord(t *testing.T) {
	if _, err := isLimitRecordLast(filepath.Join(t.TempDir(), "missing.jsonl")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("isLimitRecordLast = %v, want fs.ErrNotExist", err)
	}
}
