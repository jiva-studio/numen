package syncvault

import (
	"bytes"
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// reportUnrestoredFiles drops the files a recovery could not bring back whose record has another head now or is gone, and
// warns of the rest once they waited restore.UnrestoredWait.
func (p *pass) reportUnrestoredFiles(ctx context.Context) error {
	store := p.use.deps.Restore.Unrestored
	files, err := store.ReadUnrestoredFiles(ctx, p.id)
	if err != nil {
		return err
	}
	key := getKey(restore.UnrestoredKey, p.id)
	if len(files) == 0 {
		return p.use.deps.Health.Clear(ctx, key)
	}
	records, err := p.use.deps.State.ReadRecords(ctx, p.id)
	if err != nil {
		return err
	}
	waiting := slices.DeleteFunc(slices.Clone(files), func(one restore.UnrestoredFile) bool { return !isWaitingForHead(one, records) })
	if len(waiting) != len(files) {
		if err := store.WriteUnrestoredFiles(ctx, p.id, waiting); err != nil {
			return err
		}
	}
	overdue := restore.GetOverdueFiles(waiting, p.use.deps.Clock.Now())
	if len(overdue) == 0 {
		return p.use.deps.Health.Clear(ctx, key)
	}
	return p.use.deps.Health.Report(ctx, health.Item{
		Key: key, Severity: health.Warning, Text: restore.GetUnrestoredText(len(overdue)), Detail: restore.GetUnrestoredDetail(overdue, health.MaxDetailLength), Action: nil,
	})
}

func isWaitingForHead(file restore.UnrestoredFile, records []transfer.FileRecord) bool {
	return slices.ContainsFunc(records, func(record transfer.FileRecord) bool {
		return bytes.Equal(record.FileID, file.FileID) && bytes.Equal(record.HeadRev, file.HeadRev)
	})
}
