// Package unrestored warns of the files of a vault that the recovery after a restored server could not bring back.
package unrestored

import (
	"bytes"
	"context"
	"slices"
	"strconv"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Deps are where the files the recovery could not bring back and the records of the vault are kept.
type Deps struct {
	Unrestored ports.UnrestoredFiles
	Records    ports.Records
	Health     ports.Health
	Clock      ports.Clock
}

// ReportUnrestoredFiles warns of the files that the recovery could not bring back.
type ReportUnrestoredFiles struct {
	deps Deps
}

// NewReportUnrestoredFiles returns the use case over the dependencies.
func NewReportUnrestoredFiles(deps Deps) *ReportUnrestoredFiles {
	return &ReportUnrestoredFiles{deps: deps}
}

// Execute forgets the files whose record has a new head or none, and warns of those that waited for a head an hour
// or longer.
func (u *ReportUnrestoredFiles) Execute(ctx context.Context, id domain.VaultID) error {
	files, err := u.deps.Unrestored.ReadUnrestoredFiles(ctx, id)
	if err != nil {
		return err
	}
	key := healthkey.Create(restore.UnrestoredKey, string(id))
	if len(files) == 0 {
		return u.deps.Health.Clear(ctx, key)
	}
	records, err := u.deps.Records.ReadRecords(ctx, id)
	if err != nil {
		return err
	}
	waiting := slices.DeleteFunc(slices.Clone(files), func(one restore.UnrestoredFile) bool { return !isWaitingForHead(one, records) })
	if len(waiting) != len(files) {
		if err := u.deps.Unrestored.WriteUnrestoredFiles(ctx, id, waiting); err != nil {
			return err
		}
	}
	overdue := restore.GetOverdueFiles(waiting, u.deps.Clock.Now())
	if len(overdue) == 0 {
		return u.deps.Health.Clear(ctx, key)
	}
	return u.deps.Health.Report(ctx, health.Item{
		Key: key, Severity: health.Warning, Text: restore.UnrestoredText, Detail: restore.GetUnrestoredDetail(overdue, health.MaxDetailLength),
		Params: map[string]string{"count": strconv.Itoa(len(overdue))}, Action: nil,
	})
}

func isWaitingForHead(file restore.UnrestoredFile, records []transfer.FileRecord) bool {
	return slices.ContainsFunc(records, func(record transfer.FileRecord) bool {
		return bytes.Equal(record.FileID, file.FileID) && bytes.Equal(record.HeadRev, file.HeadRev)
	})
}
