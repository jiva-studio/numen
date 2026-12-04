// Package changes reads what changed on this device in a synced vault since its last pass.
package changes

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// State is the link and the records of a vault.
type State interface {
	ports.Links
	ports.Records
}

// Scanner lists the notes that changed on this device.
type Scanner interface {
	Execute(ctx context.Context, in transfer.ScanInput) ([]transfer.Change, error)
}

// Detector finds the files that moved and the ones that are gone.
type Detector interface {
	Execute(ctx context.Context, in transfer.ScanInput) (transfer.Scan, error)
}

// Deps are where the changes are read from.
type Deps struct {
	State  State
	Scan   Scanner
	Detect Detector
}

// Found is what changed in a vault: the records of its synced files, the files whose content changed, the moves
// and the removals, and the files whose body the storage rejected before.
type Found struct {
	Records  []transfer.FileRecord
	Changes  []transfer.Change
	Scan     transfer.Scan
	Failures []vaultlink.UploadFailure
}

// ReadChanges reads what changed on this device in a synced vault.
type ReadChanges struct {
	deps Deps
}

// NewReadChanges returns the use case over the dependencies.
func NewReadChanges(deps Deps) *ReadChanges {
	return &ReadChanges{deps: deps}
}

// Execute reads the changes of the vault. isSettlingListed is that of transfer.ScanInput.
func (u *ReadChanges) Execute(ctx context.Context, id domain.VaultID, isSettlingListed bool) (Found, error) {
	var found Found
	records, err := u.deps.State.ReadRecords(ctx, id)
	if err != nil {
		return found, err
	}
	input := transfer.ScanInput{VaultID: id, Bases: getBases(records), Records: records, IsSettlingListed: isSettlingListed}
	changes, err := u.deps.Scan.Execute(ctx, input)
	if err != nil {
		return found, err
	}
	scan, err := u.deps.Detect.Execute(ctx, input)
	if err != nil {
		return found, err
	}
	link, err := u.deps.State.ReadLink(ctx, id)
	if err != nil {
		return found, err
	}
	return Found{Records: records, Changes: changes, Scan: scan, Failures: link.UploadFailures}, nil
}

func getBases(records []transfer.FileRecord) map[string]string {
	bases := make(map[string]string, len(records))
	for _, record := range records {
		bases[record.Path] = record.BaseHash
	}
	return bases
}
