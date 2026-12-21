// Package received runs a pass over a vault that receives a share: it brings the files of the share into the vault
// and keeps the warnings of the share.
package received

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/unsaved"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	keySharedConflicts  = "shared-conflicts"
	keySharedUnverified = "shared-unverified"
	keyShareEnded       = "share-ended"
	textShareEnded      = "The owner ended this share"
)

// Receiver brings the files of a received share into its vault.
type Receiver interface {
	Execute(ctx context.Context, id domain.VaultID) (restore.PullResult, error)
}

// Deps are what a pass over a received share needs.
type Deps struct {
	Receive  Receiver
	Health   ports.Health
	Progress ports.Statuses
	Clock    ports.Clock
}

// SyncReceivedShares runs one pass over a vault that receives a share.
type SyncReceivedShares struct {
	receive  Receiver
	health   ports.Health
	progress ports.Statuses
	clock    ports.Clock
}

// NewSyncReceivedShares returns the use case over the dependencies.
func NewSyncReceivedShares(deps Deps) *SyncReceivedShares {
	return &SyncReceivedShares{receive: deps.Receive, health: deps.Health, progress: deps.Progress, clock: deps.Clock}
}

// Execute brings the files of the share into the vault, keeps its warnings and the time of the pass. It returns
// share.ErrEnded, with the warning raised, once the owner ended the share.
func (u *SyncReceivedShares) Execute(ctx context.Context, id domain.VaultID) error {
	result, err := u.receive.Execute(ctx, id)
	if errors.Is(err, share.ErrEnded) {
		return errors.Join(err, u.raise(ctx, getKey(keyShareEnded, id), textShareEnded))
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
	return u.progress.WriteStatus(ctx, id, ports.Status{LastSyncedAt: u.clock.Now(), ConflictCount: len(result.Conflicts), IsKeyPending: false})
}

func getKey(key string, id domain.VaultID) string { return healthkey.Create(key, string(id)) }

func (u *SyncReceivedShares) raise(ctx context.Context, key, text string) error {
	return u.health.Report(ctx, health.Item{Key: key, Severity: health.Warning, Text: text, Detail: "", Action: nil})
}

func (u *SyncReceivedShares) reportShared(ctx context.Context, id domain.VaultID, conflicts, unverified int) error {
	if err := u.toggle(ctx, getKey(keySharedConflicts, id), conflicts, getSharedConflictText(conflicts)); err != nil {
		return err
	}
	return u.toggle(ctx, getKey(keySharedUnverified, id), unverified, "Some changes of this shared vault could not be verified")
}

func (u *SyncReceivedShares) toggle(ctx context.Context, key string, count int, text string) error {
	if count == 0 {
		return u.health.Clear(ctx, key)
	}
	return u.raise(ctx, key, text)
}

func (u *SyncReceivedShares) reportUnsaved(ctx context.Context, id domain.VaultID, paths []string) error {
	key := getKey(unsaved.Key, id)
	if len(paths) == 0 {
		return u.health.Clear(ctx, key)
	}
	return u.health.Report(ctx, health.Item{
		Key: key, Severity: health.Warning, Text: unsaved.GetText(len(paths)), Detail: unsaved.GetDetail(paths, health.MaxDetailLength), Action: nil,
	})
}

func getSharedConflictText(count int) string {
	if count == 1 {
		return "1 note of this shared vault was changed here"
	}
	return fmt.Sprintf("%d notes of this shared vault were changed here", count)
}
