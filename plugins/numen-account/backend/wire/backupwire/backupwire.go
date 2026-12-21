// Package backupwire answers the methods about the record of the backup of the identity at the account server.
package backupwire

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/backup"
)

// Backup answers the methods about the record of the backup.
type Backup struct {
	read *backup.ReadBackup
	mark *backup.MarkBackedUp
}

// New returns the methods over the use cases they run.
func New(read *backup.ReadBackup, mark *backup.MarkBackedUp) *Backup {
	return &Backup{read: read, mark: mark}
}

// GetBackup returns when the server first recorded the backup. A device with no identity, or on which the person did not
// choose to use the account server, gets an empty answer and the server is not asked.
func (b *Backup) GetBackup(ctx context.Context, _ api.GetBackupRequest) (api.GetBackupResponse, error) {
	at, err := b.read.Execute(ctx)
	if errors.Is(err, session.ErrNoIdentity) {
		return api.GetBackupResponse{HasIdentity: false, BackedUpAt: ""}, nil
	}
	if errors.Is(err, session.ErrNotChosen) {
		return api.GetBackupResponse{HasIdentity: true, BackedUpAt: ""}, nil
	}
	if err != nil {
		return api.GetBackupResponse{}, err
	}
	return api.GetBackupResponse{HasIdentity: true, BackedUpAt: formatTime(at)}, nil
}

// MarkBackedUp records the backup at the server and returns the time of the first record.
func (b *Backup) MarkBackedUp(ctx context.Context, _ api.MarkBackedUpRequest) (api.MarkBackedUpResponse, error) {
	at, err := b.mark.Execute(ctx)
	if err != nil {
		return api.MarkBackedUpResponse{}, err
	}
	return api.MarkBackedUpResponse{BackedUpAt: formatTime(at)}, nil
}

func formatTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}
