package logs

import (
	"fmt"
	"strconv"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

// MaxCrashTextBytes bounds the crash text copied into the log; the head holds the panic and the stack
// of the goroutine that crashed.
const MaxCrashTextBytes = logs.MaxCrashTextBytes

// CrashMessage is the message of the log entry that reports a crash of an earlier run.
const CrashMessage = "Numen crashed in an earlier run"

// CrashRecords reads and clears what an earlier run of the process wrote when it crashed.
type CrashRecords interface {
	ReadCrash() (logs.Crash, bool, error)
	ClearCrash() error
}

// EntryRecorder applies the active log level, writes the entry to the log stream and the log file,
// and reports whether the log file persisted it.
type EntryRecorder interface {
	Write(entry logs.Entry) (bool, error)
}

// ReportCrash writes the crash an earlier run left behind into the log as one error entry, once.
type ReportCrash struct {
	crashes CrashRecords
	record  EntryRecorder
}

// NewReportCrash returns the use case over the crash records and the log.
func NewReportCrash(crashes CrashRecords, record EntryRecorder) *ReportCrash {
	return &ReportCrash{crashes: crashes, record: record}
}

// Execute records the crash of an earlier run as an error entry and clears the crash file once the
// log file persists the entry. It records nothing when no run crashed.
func (r *ReportCrash) Execute() error {
	crash, found, err := r.crashes.ReadCrash()
	if err != nil {
		return fmt.Errorf("report crash: %w", err)
	}
	if !found {
		return nil
	}
	text := crash.Text
	if len(text) > MaxCrashTextBytes {
		text = text[:MaxCrashTextBytes]
	}
	written, err := r.record.Write(logs.Entry{
		Level:      logs.LevelError,
		Source:     logs.SourceCore,
		Message:    CrashMessage + "\n\n" + text,
		Properties: map[string]string{"crashedAt": strconv.Quote(crash.WrittenAt.UTC().Format(time.RFC3339))},
	})
	if err != nil {
		return fmt.Errorf("report crash: %w", err)
	}
	if !written {
		return nil
	}
	if err := r.crashes.ClearCrash(); err != nil {
		return fmt.Errorf("report crash: %w", err)
	}
	return nil
}
