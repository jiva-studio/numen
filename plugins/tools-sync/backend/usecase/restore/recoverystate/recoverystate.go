// Package recoverystate holds what one recovery of a vault knows while it runs: the records of the vault, the link
// with the files left to examine, and the removals the link of the store does not hold yet.
package recoverystate

import (
	"bytes"
	"slices"

	domainrestore "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

// State is the state of one recovery of a vault.
type State struct {
	records []transfer.FileRecord
	link    vaultlink.Link
	removed []vaultlink.RemovedFile
}

// New returns the state of a recovery that starts from the link and the records of the vault.
func New(link vaultlink.Link, records []transfer.FileRecord) *State {
	return &State{records: records, link: link, removed: nil}
}

// GetRecord returns the record of the file, or an empty record when the vault has none.
func (s *State) GetRecord(fileID []byte) transfer.FileRecord {
	if at := slices.IndexFunc(s.records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, fileID) }); at >= 0 {
		return s.records[at]
	}
	return transfer.NewEmptyRecord()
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

// DeleteRecord drops the record of the file.
func (s *State) DeleteRecord(fileID []byte) {
	s.records = slices.DeleteFunc(s.records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, fileID) })
}

// ListRecords returns the records of the vault.
func (s *State) ListRecords() []transfer.FileRecord { return s.records }

// AddRemoved adds a file the recovery removed on the server to the link and to the removals to write.
func (s *State) AddRemoved(gone vaultlink.RemovedFile) {
	s.link.AddRemoved(gone)
	s.removed = append(s.removed, gone)
}

// TakeRemoved returns the removals to write and forgets them.
func (s *State) TakeRemoved() []vaultlink.RemovedFile {
	removed := s.removed
	s.removed = nil
	return removed
}

// ListKnownFiles returns the files this device synced: the records, then the removed files that have no record and
// no local file of their path in hashes.
func (s *State) ListKnownFiles(hashes map[string]string) []domainrestore.SyncedFile {
	known := make([]domainrestore.SyncedFile, len(s.records), len(s.records)+len(s.link.Removed))
	for i, record := range s.records {
		known[i] = domainrestore.SyncedFile{FileID: record.FileID, Path: record.Path, BaseHash: record.BaseHash, HeadRev: record.HeadRev, Version: record.Version}
	}
	for _, gone := range s.link.Removed {
		_, isLocal := hashes[gone.Path]
		isKnown := slices.ContainsFunc(s.records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, gone.FileID) })
		if !isLocal && !isKnown {
			known = append(known, domainrestore.SyncedFile{FileID: gone.FileID, Path: gone.Path, BaseHash: "", HeadRev: gone.HeadRev, Version: gone.Version})
		}
	}
	return known
}

// IsPending reports whether the file is left to examine: every file is, before the recovery wrote its progress.
func (s *State) IsPending(fileID []byte) bool {
	return s.link.Recovery == nil || slices.ContainsFunc(s.link.Recovery.Pending, func(id []byte) bool { return bytes.Equal(id, fileID) })
}

// HasProgress reports whether the link holds the progress of a recovery.
func (s *State) HasProgress() bool { return s.link.Recovery != nil }

// StartProgress sets the files left to examine.
func (s *State) StartProgress(pending [][]byte) {
	s.link.Recovery = &vaultlink.RecoveryProgress{Pending: pending}
}

// FinishPending drops the examined files from the files left to examine.
func (s *State) FinishPending(isDone func(id []byte) bool) {
	s.link.Recovery.Pending = slices.DeleteFunc(s.link.Recovery.Pending, isDone)
}
