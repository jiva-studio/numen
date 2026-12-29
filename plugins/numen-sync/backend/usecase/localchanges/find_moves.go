package localchanges

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

// FindMoves finds the synced files the person moved on this device.
type FindMoves struct {
	scan   *ScanLocalChanges
	detect *DetectMoves
}

// NewFindMoves returns the use case over the scan of the vault and the detection of moves.
func NewFindMoves(scan *ScanLocalChanges, detect *DetectMoves) *FindMoves {
	return &FindMoves{scan: scan, detect: detect}
}

// Execute follows the file change feed of the vault and returns the records whose file has another path now, the files
// written less than ten seconds ago too.
func (u *FindMoves) Execute(ctx context.Context, id domain.VaultID, records []transfer.FileRecord) ([]transfer.Move, error) {
	records = transfer.GetNoteRecords(records)
	in := transfer.ScanInput{
		VaultID: id, Bases: transfer.GetBases(records), Records: records,
		ScanMode: transfer.ScanMode{IsSettlingListed: true, IsUnreadableRefused: false},
	}
	_, seen, err := u.scan.Execute(ctx, in)
	if err != nil {
		return nil, err
	}
	return u.detect.FindMoves(ctx, in, seen)
}
