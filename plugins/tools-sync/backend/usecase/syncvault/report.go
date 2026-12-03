package syncvault

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	hostdomain "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	keyConflicts              = "conflicts"
	keyUnverified             = "unverified-changes"
	keyCaseClash              = "case-clash"
	keyUploadReservationsFull = "unfinished-uploads"
	keyStorageFull            = "storage-full"
	keyWentBack               = "restore-went-back"
	keyEpochUntrusted         = "restore-epoch-untrusted"
	keyDiverged               = "restore-diverged"
	keyRejected               = "storage-rejected"
	keyRotationPending        = "share-rotation-pending"

	keyOtherIdentity = "other-identity"

	textWentBack       = "The sync server went back to an earlier state"
	textEpochUntrusted = "The restore announcement of the sync server is not signed by a known root key and was ignored"
	textDiverged       = "The sync server holds another history than this computer"
	textEpochMismatch  = "The sync server reported a restore that its signed announcement does not confirm, so nothing was changed"
	textOtherIdentity  = "This vault was synced with another identity, so it is synced again with the current one."
	textReadOnly       = "the account is read-only"
)

type reporter struct {
	health       ports.Health
	subscription SubscriptionReader
}

func getKey(key string, id hostdomain.VaultID) string { return healthkey.Create(key, string(id)) }

func (r reporter) raise(ctx context.Context, key, text string) error {
	return r.health.Report(ctx, health.Item{Key: key, Severity: health.Warning, Text: text, Detail: "", Action: nil})
}

func (r reporter) settle(ctx context.Context, id hostdomain.VaultID, err error) error {
	var quota transfer.QuotaExceededError
	var restricted transfer.AccountRestrictedError
	var notReady transfer.BlobNotReadyError
	var pending share.RotationPendingError
	switch {
	case errors.Is(err, transfer.ErrUploadReservationsFull):
		if err := r.health.Clear(ctx, getKey(keyStorageFull, id)); err != nil {
			return err
		}
		return r.raise(ctx, getKey(keyUploadReservationsFull, id), "Too many uploads are unfinished. Try again later.")
	case errors.As(err, &quota):
		if err := r.health.Clear(ctx, getKey(keyUploadReservationsFull, id)); err != nil {
			return err
		}
		return r.raise(ctx, getKey(keyStorageFull, id), "Cloud storage is full: changes stay on this device")
	case errors.As(err, &restricted):
		item := health.Item{
			Key: domain.RefusedKey, Severity: health.Warning, Text: domain.GetRefusedText(textReadOnly), Detail: domain.GetRestrictedDetail(restricted.ReasonCode), Action: nil,
		}
		if err := r.health.Report(ctx, item); err != nil {
			return err
		}
		return domain.ErrWritesRefused
	case errors.Is(err, transfer.ErrWriteNotAllowed):
		return r.raise(ctx, domain.WarningKey, r.getRefusedText(ctx))
	case errors.As(err, &pending):
		return r.raise(ctx, getKey(keyRotationPending, id), GetRotationPendingText(pending.Folders))
	case errors.As(err, &notReady):
		return nil
	}
	return err
}

// tally is what a pass found to warn of. The server tells the clashes in its answers to
// commits, so a pass whose changes stay unsent does not know them and leaves their warning as it is.
type tally struct {
	conflicts    int
	unverified   int
	clashes      int
	isClashKnown bool
	failures     []vaultlink.UploadFailure
}

func (r reporter) report(ctx context.Context, id hostdomain.VaultID, found tally) error {
	if err := r.health.Clear(ctx, domain.WarningKey); err != nil {
		return err
	}
	if err := r.health.Clear(ctx, getKey(keyUploadReservationsFull, id)); err != nil {
		return err
	}
	if err := r.health.Clear(ctx, getKey(keyStorageFull, id)); err != nil {
		return err
	}
	if err := r.health.Clear(ctx, getKey(keyOtherIdentity, id)); err != nil {
		return err
	}
	if err := r.toggle(ctx, getKey(keyConflicts, id), found.conflicts, GetConflictText(found.conflicts)); err != nil {
		return err
	}
	if err := r.toggleClashes(ctx, id, found); err != nil {
		return err
	}
	if err := r.reportFailures(ctx, getKey(keyRejected, id), found.failures); err != nil {
		return err
	}
	return r.toggle(ctx, getKey(keyUnverified, id), found.unverified, "Some changes of your other computers could not be verified")
}

func (r reporter) toggleClashes(ctx context.Context, id hostdomain.VaultID, found tally) error {
	if !found.isClashKnown {
		return nil
	}
	return r.toggle(ctx, getKey(keyCaseClash, id), found.clashes, GetCaseClashText(found.clashes))
}

func (r reporter) toggle(ctx context.Context, key string, count int, text string) error {
	if count == 0 {
		return r.health.Clear(ctx, key)
	}
	return r.raise(ctx, key, text)
}

// GetConflictText is what the warning of files changed on two computers says.
func GetConflictText(count int) string {
	if count == 1 {
		return "1 file changed on two computers"
	}
	return fmt.Sprintf("%d files changed on two computers", count)
}

// GetCaseClashText is what the warning of files whose names match other names says.
func GetCaseClashText(count int) string {
	if count == 1 {
		return "1 file is not synced: its name matches another name"
	}
	return fmt.Sprintf("%d files are not synced: their names match other names", count)
}

func (r reporter) getRefusedText(ctx context.Context) string {
	state, err := r.subscription.Execute(ctx)
	if err == nil {
		if text := domain.GetWarningText(state); text != "" {
			return text
		}
	}
	return domain.GetWarningText(domain.State{
		Phase: domain.PhaseNone, PeriodEnd: time.Time{}, WritesEnd: time.Time{}, DeleteAt: time.Time{},
		PlanID: "", QuotaBytes: 0, UsedBytes: 0, IsTrial: false, Role: domain.RoleNone, Actions: nil,
	})
}

func (r reporter) clearRefused(ctx context.Context) error {
	return r.health.Clear(ctx, domain.RefusedKey)
}

func (r reporter) clearRestore(ctx context.Context, id hostdomain.VaultID) error {
	for _, key := range []string{keyWentBack, keyEpochUntrusted, keyDiverged} {
		if err := r.health.Clear(ctx, getKey(key, id)); err != nil {
			return err
		}
	}
	return nil
}

func (r reporter) reportFailures(ctx context.Context, key string, failures []vaultlink.UploadFailure) error {
	if len(failures) == 0 {
		return r.health.Clear(ctx, key)
	}
	lines := make([]string, len(failures))
	for i, failure := range failures {
		lines[i] = failure.Path + ": " + failure.Reason
	}
	return r.health.Report(ctx, health.Item{
		Key: key, Severity: health.Warning, Text: GetRejectedText(len(failures)), Detail: truncate(strings.Join(lines, "\n"), maxDetail), Action: nil,
	})
}

// GetRejectedText is what the warning of files whose body the storage rejected says.
func GetRejectedText(count int) string {
	if count == 1 {
		return "1 file is not synced: the cloud storage rejected it"
	}
	return fmt.Sprintf("%d files are not synced: the cloud storage rejected them", count)
}

// GetRotationPendingText is what the warning of shared folders that wait for a new key says.
func GetRotationPendingText(folders []string) string {
	quoted := make([]string, len(folders))
	for i, folder := range folders {
		quoted[i] = strconv.Quote(folder)
	}
	if len(folders) == 1 {
		return fmt.Sprintf("The shared folder %s needs a new key before notes are sent; Numen Sync tries again on the next sync", quoted[0])
	}
	return fmt.Sprintf("The shared folders %s need a new key before notes are sent; Numen Sync tries again on the next sync", strings.Join(quoted, ", "))
}
