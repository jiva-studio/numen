// Package rollback tells the revisions a pull must not apply: the head this device holds, an older revision, and a
// version its history does not explain.
package rollback

import (
	"bytes"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

// maxVersionStep is the most a revision may rise above the highest version this device knows for its file. A restored
// server loses edits and the author continues above them, so a gap is not an error, but no file has this many edits.
const maxVersionStep = 1 << 24

// Detector compares revisions with the versions the link and the files waiting for a restore hold.
type Detector struct {
	link       *vaultlink.Link
	unrestored []restore.UnrestoredFile
}

// New returns the detector over the link of the vault and its files waiting for a restore.
func New(link *vaultlink.Link, unrestored []restore.UnrestoredFile) *Detector {
	return &Detector{link: link, unrestored: unrestored}
}

// IsKnownHead reports whether the revision is the head this device holds, or the server copy of a file waiting for a restore.
func (d *Detector) IsKnownHead(stored *note.StoredRevision, record transfer.FileRecord, isKnown bool) bool {
	if !isKnown {
		return false
	}
	if bytes.Equal(record.HeadRev, stored.ID) {
		return true
	}
	lost, isLost := restore.FindWaitingFile(d.unrestored, record.FileID, record.HeadRev)
	return isLost && bytes.Equal(lost.ServerRev, stored.ID)
}

// IsRegressed reports whether the revision is not newer than the version this device knows for its file.
func (d *Detector) IsRegressed(rev *note.Revision, record transfer.FileRecord, isKnown bool) bool {
	floor := d.link.GetFloor(rev.FileID)
	if !isKnown {
		return rev.FileVersion <= floor
	}
	if lost, isLost := restore.FindWaitingFile(d.unrestored, record.FileID, record.HeadRev); isLost {
		return rev.FileVersion <= max(floor, lost.ServerVersion)
	}
	return rev.FileVersion <= max(floor, record.Version)
}

// IsJump reports whether the version of the revision rises further above the known version than any file is edited.
func (d *Detector) IsJump(rev *note.Revision, record transfer.FileRecord, isKnown bool) bool {
	floor := d.link.GetFloor(rev.FileID)
	if isKnown {
		floor = max(floor, record.Version)
	}
	return rev.FileVersion > floor && rev.FileVersion-floor > maxVersionStep
}
