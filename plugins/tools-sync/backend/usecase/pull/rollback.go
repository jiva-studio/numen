package pull

import (
	"bytes"
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// KeyRollback is the health item of a revision from the server that is older than the head this device holds.
const KeyRollback = "rollback-detected"

func (r *run) isKnownHead(stored *note.StoredRevision, record transfer.FileRecord, isKnown bool) bool {
	if !isKnown {
		return false
	}
	if bytes.Equal(record.HeadRev, stored.ID) {
		return true
	}
	lost, isLost := restore.FindWaitingFile(r.unrestored, record.FileID, record.HeadRev)
	return isLost && bytes.Equal(lost.ServerRev, stored.ID)
}

func (r *run) isRegressed(rev *note.Revision, record transfer.FileRecord, isKnown bool) bool {
	floor := r.link.GetFloor(rev.FileID)
	if !isKnown {
		return rev.FileVersion <= floor
	}
	if lost, isLost := restore.FindWaitingFile(r.unrestored, record.FileID, record.HeadRev); isLost {
		return rev.FileVersion <= max(floor, lost.ServerVersion)
	}
	return rev.FileVersion <= max(floor, record.Version)
}

func (r *run) recordRollback(meta note.Meta, rev *note.Revision) error {
	if err := checkRoom(len(r.rolledBack)); err != nil {
		return err
	}
	text := meta.Path
	if rev.IsDeleted {
		text = fmt.Sprintf("%x", rev.FileID)
	}
	r.rolledBack = append(r.rolledBack, text)
	return nil
}

func (r *run) reportRollbacks(ctx context.Context) error {
	if len(r.rolledBack) == 0 {
		return r.deps.Health.Clear(ctx, KeyRollback)
	}
	return r.deps.Health.Report(ctx, health.Item{
		Key: KeyRollback, Severity: health.Error, Text: "The sync server sent an older version of a file", Detail: r.rolledBack[0], Action: nil,
	})
}
