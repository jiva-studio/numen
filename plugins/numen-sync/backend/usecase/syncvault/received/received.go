// Package received runs a pass over a vault that receives a share: it brings the files of the share into the vault
// and keeps the warnings of the share.
package received

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/unsaved"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	keySharedConflicts  = "shared-conflicts"
	keySharedUnverified = "shared-unverified"
	keyShareEnded       = "share-ended"
	textShareEnded      = "health.shareEnded"
)

// Receiver brings the files of a received share into its vault.
type Receiver interface {
	Execute(ctx context.Context, id domain.VaultID) (restore.PullResult, error)
}

// FileList tells the host that it holds every file of a received share.
type FileList interface {
	ExecuteReceived(ctx context.Context, id domain.VaultID, at time.Time) error
}

// Deps are what a pass over a received share needs.
type Deps struct {
	Receive  Receiver
	Files    FileList
	Health   ports.Health
	Progress ports.Statuses
	Clock    ports.Clock
}

// SyncReceivedShares runs one pass over a vault that receives a share.
type SyncReceivedShares struct {
	receive  Receiver
	files    FileList
	health   ports.Health
	progress ports.Statuses
	clock    ports.Clock
}

// NewSyncReceivedShares returns the use case over the dependencies.
func NewSyncReceivedShares(deps Deps) *SyncReceivedShares {
	return &SyncReceivedShares{receive: deps.Receive, files: deps.Files, health: deps.Health, progress: deps.Progress, clock: deps.Clock}
}

// Execute brings the files of the share into the vault, keeps its warnings and the time of the pass. It returns
// share.ErrEnded, with the warning raised, once the owner ended the share. A pass that read every change of the share tells the
// host so, with the time the pass started.
func (u *SyncReceivedShares) Execute(ctx context.Context, id domain.VaultID) error {
	startedAt := u.clock.Now()
	result, err := u.receive.Execute(ctx, id)
	if errors.Is(err, share.ErrEnded) {
		return errors.Join(err, u.raise(ctx, getKey(keyShareEnded, id), textShareEnded, nil))
	}
	if err != nil {
		return err
	}
	if err := u.reportShared(ctx, id, len(result.Conflicts), result.Unverified); err != nil {
		return err
	}
	if err := u.reportUnsaved(ctx, id, result.Unsaved); err != nil {
		return err
	}
	status := ports.Status{LastSyncedAt: u.clock.Now(), ConflictCount: len(result.Conflicts), IsKeyPending: false}
	if err := u.progress.WriteStatus(ctx, id, status); err != nil || !result.IsComplete {
		return err
	}
	return u.files.ExecuteReceived(ctx, id, startedAt)
}

func getKey(key string, id domain.VaultID) string { return healthkey.Create(key, string(id)) }

func (u *SyncReceivedShares) raise(ctx context.Context, key, text string, params map[string]string) error {
	return u.health.Report(ctx, health.Item{Key: key, Severity: health.Warning, Text: text, Detail: "", Params: params, Action: nil})
}

func (u *SyncReceivedShares) reportShared(ctx context.Context, id domain.VaultID, conflicts, unverified int) error {
	if err := u.toggle(ctx, getKey(keySharedConflicts, id), conflicts, "health.sharedConflicts", createCount(conflicts)); err != nil {
		return err
	}
	return u.toggle(ctx, getKey(keySharedUnverified, id), unverified, "health.sharedUnverified", nil)
}

func (u *SyncReceivedShares) toggle(ctx context.Context, key string, count int, text string, params map[string]string) error {
	if count == 0 {
		return u.health.Clear(ctx, key)
	}
	return u.raise(ctx, key, text, params)
}

func (u *SyncReceivedShares) reportUnsaved(ctx context.Context, id domain.VaultID, paths []string) error {
	key := getKey(unsaved.Key, id)
	if len(paths) == 0 {
		return u.health.Clear(ctx, key)
	}
	return u.health.Report(ctx, health.Item{
		Key: key, Severity: health.Warning, Text: unsaved.Text, Detail: unsaved.GetDetail(paths, health.MaxDetailLength), Params: createCount(len(paths)), Action: nil,
	})
}

func createCount(count int) map[string]string { return map[string]string{"count": strconv.Itoa(count)} }
