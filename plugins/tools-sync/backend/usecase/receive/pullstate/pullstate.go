// Package pullstate holds what one pull of a received share knows while it runs: the records of the vault, the
// result so far, and the sequence the cursor of the share stays at for a change the pull could not apply.
package pullstate

import (
	"bytes"
	"slices"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// State is the state of one pull.
type State struct {
	records []transfer.FileRecord
	result  restore.PullResult
	holdSeq uint64
	isHeld  bool
}

// New returns the state of a pull that starts from the records of the vault.
func New(records []transfer.FileRecord) *State {
	return &State{
		records: records, holdSeq: 0, isHeld: false,
		result: restore.PullResult{Verdict: restore.Same, EpochID: nil, Applied: nil, Conflicts: nil, Unverified: 0, Resolved: nil, Unsaved: nil},
	}
}

// GetRecord returns the record of the file, and false with an empty record when the vault has none.
func (s *State) GetRecord(fileID []byte) (transfer.FileRecord, bool) {
	at := slices.IndexFunc(s.records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, fileID) })
	if at < 0 {
		return transfer.NewEmptyRecord(), false
	}
	return s.records[at], true
}

// SetRecord replaces the record of the file, or appends it.
func (s *State) SetRecord(record transfer.FileRecord) {
	at := slices.IndexFunc(s.records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, record.FileID) })
	if at < 0 {
		s.records = append(s.records, record)
		return
	}
	s.records[at] = record
}

// RemoveRecord drops the record of the file.
func (s *State) RemoveRecord(fileID []byte) {
	s.records = slices.DeleteFunc(s.records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, fileID) })
}

// ListRecords returns the records of the vault.
func (s *State) ListRecords() []transfer.FileRecord { return s.records }

// Hold keeps the cursor of the share before the change of the sequence.
func (s *State) Hold(seq uint64) {
	if !s.isHeld || seq-1 < s.holdSeq {
		s.holdSeq, s.isHeld = seq-1, true
	}
}

// AddUnsaved counts the path as a file the pull could not write, and holds the cursor before its change.
func (s *State) AddUnsaved(path string, seq uint64) {
	if !slices.Contains(s.result.Unsaved, path) {
		s.result.Unsaved = append(s.result.Unsaved, path)
	}
	s.Hold(seq)
}

// AddConflict counts the path as a file changed on this device, and holds the cursor before its change.
func (s *State) AddConflict(path string, seq uint64) {
	if !slices.Contains(s.result.Conflicts, path) {
		s.result.Conflicts = append(s.result.Conflicts, path)
	}
	s.Hold(seq)
}

// AddApplied counts the path as a file the pull wrote.
func (s *State) AddApplied(path string) { s.result.Applied = append(s.result.Applied, path) }

// AddUnverified counts a change that does not verify.
func (s *State) AddUnverified() { s.result.Unverified++ }

// GetResult returns the result so far.
func (s *State) GetResult() restore.PullResult { return s.result }

// GetCursor returns the sequence the cursor of the share moves to after a page that ends at next.
func (s *State) GetCursor(next uint64) uint64 {
	if s.isHeld {
		return s.holdSeq
	}
	return next
}
