package logs

import (
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// Store persists a structured log entry and reports whether it was written.
type Store interface {
	WriteEntry(entry logs.Entry) (bool, error)
}

// EntryAppender appends a normalized log entry to an in-memory buffer.
type EntryAppender interface {
	Append(entry logs.Entry)
}

// Record validates, filters by the active log level, buffers and persists a structured log entry.
type Record struct {
	entries  EntryAppender
	store    Store
	getLevel func() logs.Level
	clock    machineport.Clock
}

// NewRecord returns the use case over the in-memory buffer, the file store, the active log level
// reader and the clock.
func NewRecord(entries EntryAppender, store Store, level func() logs.Level, clock machineport.Clock) *Record {
	return &Record{
		entries:  entries,
		store:    store,
		getLevel: level,
		clock:    clock,
	}
}

// Write normalizes entry, drops it when its severity is below the configured level, appends it to
// the in-memory stream and writes it to the store. It reports whether the store persisted the entry.
func (r *Record) Write(entry logs.Entry) (bool, error) {
	activeLevel := logs.DefaultLevel
	if r.getLevel != nil {
		activeLevel = r.getLevel()
	}
	var now time.Time
	if entry.Time.IsZero() && r.clock != nil {
		now = r.clock.Now()
	}
	normalized, shouldRecord, err := logs.Prepare(entry, activeLevel, now)
	if err != nil || !shouldRecord {
		return false, err
	}
	if r.entries != nil {
		r.entries.Append(normalized)
	}
	if r.store == nil {
		return false, nil
	}
	return r.store.WriteEntry(normalized)
}

// Execute normalizes entry, drops it when its severity is below the configured level, appends it to
// the in-memory stream and writes it to the store.
func (r *Record) Execute(entry logs.Entry) error {
	_, err := r.Write(entry)
	return err
}
