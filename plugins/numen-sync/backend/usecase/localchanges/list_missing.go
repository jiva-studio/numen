package localchanges

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/missingfiles"
)

func (u *ScanLocalChanges) listMissingFiles(ctx context.Context, in transfer.ScanInput, seen map[string]note.FileSnapshot) error {
	missing, err := missingfiles.FindRecords(ctx, u.deps.Host.GetFiles(in.VaultID), in.Records, seen)
	if err != nil || len(missing) == 0 {
		return err
	}
	pausedPaths, err := u.getPausedPaths(ctx, in.VaultID)
	if err != nil {
		return err
	}
	return missingfiles.List(ctx, u.deps.Host.GetAbsent(in.VaultID), missing, pausedPaths)
}

func (u *ScanLocalChanges) getPausedPaths(ctx context.Context, id domain.VaultID) (map[string]bool, error) {
	paused, err := u.deps.Pending.ReadPending(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read the paused removals: %w", err)
	}
	paths := map[string]bool{}
	if paused == nil || paused.Direction != transfer.DirectionSend {
		return paths, nil
	}
	for _, file := range paused.Files {
		paths[file.Path] = true
	}
	return paths, nil
}
