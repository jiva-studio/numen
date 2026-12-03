package logfiles

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

const crashFileName = "crash.txt"

// CrashFile is the file in the logs folder that receives the runtime's report of an unrecovered panic
// or a fatal error. It stays empty while no run crashes.
type CrashFile struct {
	path string
}

// NewCrashFileBesideIndex returns the crash file in the logs folder beside indexPath, or one that records
// and holds nothing when indexPath is empty.
func NewCrashFileBesideIndex(indexPath string) *CrashFile {
	if indexPath == "" {
		return &CrashFile{}
	}
	return &CrashFile{path: filepath.Join(filepath.Dir(indexPath), "logs", crashFileName)}
}

// SetAsCrashOutput makes the runtime append the report of an unrecovered panic or a fatal error of
// this process, with the stacks of all goroutines, to the crash file.
func (c *CrashFile) SetAsCrashOutput() error {
	if c.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.path), privateDirMode); err != nil {
		return fmt.Errorf("create log directory %s: %w", filepath.Dir(c.path), err)
	}
	file, err := os.OpenFile(c.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, privateFileMode)
	if err != nil {
		return fmt.Errorf("open crash file %s: %w", c.path, err)
	}
	setErr := debug.SetCrashOutput(file, debug.CrashOptions{})
	return errors.Join(setErr, file.Close())
}

// ReadCrash returns what earlier runs wrote to the crash file, and false when the file is absent or
// empty.
func (c *CrashFile) ReadCrash() (logs.Crash, bool, error) {
	if c.path == "" {
		return logs.Crash{}, false, nil
	}
	text, err := os.ReadFile(c.path)
	if errors.Is(err, fs.ErrNotExist) {
		return logs.Crash{}, false, nil
	}
	if err != nil {
		return logs.Crash{}, false, fmt.Errorf("read crash file %s: %w", c.path, err)
	}
	if len(text) == 0 {
		return logs.Crash{}, false, nil
	}
	info, err := os.Stat(c.path)
	if err != nil {
		return logs.Crash{}, false, fmt.Errorf("read crash file %s: %w", c.path, err)
	}
	return logs.Crash{Text: string(text), WrittenAt: info.ModTime()}, true, nil
}

// ClearCrash empties the crash file. It truncates rather than removes the file because this process
// holds it open as its crash output, and a removed file would take this run's crash with it.
func (c *CrashFile) ClearCrash() error {
	if err := os.Truncate(c.path, 0); err != nil {
		return fmt.Errorf("clear crash file %s: %w", c.path, err)
	}
	return nil
}
