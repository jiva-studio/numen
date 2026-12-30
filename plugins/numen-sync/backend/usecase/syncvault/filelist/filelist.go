// Package filelist tells the host when it knows every file of a synced vault.
package filelist

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Deps are where the files of a vault are read from.
type Deps struct {
	Host      ports.Host
	Records   ports.Records
	Sightings ports.Sightings
}

// ReportCompleteList tells the host that it holds or lists every file of a synced vault.
type ReportCompleteList struct{ deps Deps }

// NewReportCompleteList returns the use case over the dependencies.
func NewReportCompleteList(deps Deps) *ReportCompleteList { return &ReportCompleteList{deps: deps} }

// PutFileList tells the host that the server can have files of the vault that are not on this device.
func (u *ReportCompleteList) PutFileList(ctx context.Context, id domain.VaultID) error {
	if err := u.deps.Host.GetAbsent(id).PutAbsentFiles(ctx, nil); err != nil {
		return fmt.Errorf("put an empty list of absent files: %w", err)
	}
	return nil
}

// Execute states the time at which a pass that pulled everything started. It states nothing while the vault here has not the
// files of the server: a removal or a change that is not sent yet, or a file that is neither held nor listed.
func (u *ReportCompleteList) Execute(ctx context.Context, id domain.VaultID, at time.Time) error {
	records, err := u.deps.Records.ReadRecords(ctx, id)
	if err != nil {
		return err
	}
	seen, err := u.deps.Sightings.ReadSightings(ctx, id)
	if err != nil {
		return err
	}
	absent := u.deps.Host.GetAbsent(id)
	files, err := absent.ListAbsentFiles(ctx)
	if err != nil {
		return err
	}
	known := make(map[string]string, len(files)+len(seen))
	for _, one := range files {
		known[one.Path] = strings.ToLower(one.Hash)
	}
	for path, one := range seen {
		known[path] = one.Hash
	}
	for _, record := range transfer.GetNoteRecords(records) {
		if record.BaseHash != "" && known[record.Path] == record.BaseHash {
			continue
		}
		isHeld, err := u.isHeld(ctx, id, record)
		if err != nil || !isHeld {
			return err
		}
	}
	return absent.CompleteAbsentFiles(ctx, at)
}

// ExecuteReceived states the time at which a pass that read every change of a received share started. A pass placed every recorded
// file here, so one that is gone was deleted here, and this device sends no change of a received share.
func (u *ReportCompleteList) ExecuteReceived(ctx context.Context, id domain.VaultID, at time.Time) error {
	return u.deps.Host.GetAbsent(id).CompleteAbsentFiles(ctx, at)
}

func (u *ReportCompleteList) isHeld(ctx context.Context, id domain.VaultID, record transfer.FileRecord) (bool, error) {
	stat, err := u.deps.Host.GetFiles(id).StatFile(ctx, record.Path)
	// A file the vault ignores is on the disk.
	if errors.Is(err, host.ErrNotANote) {
		return true, nil
	}
	if err != nil {
		return false, ctx.Err()
	}
	return stat.Hash != "" && stat.Hash == record.BaseHash, nil
}
