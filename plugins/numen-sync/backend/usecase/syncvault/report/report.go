// Package report keeps the warnings a pass over a synced vault raises: what it found, and the errors of the server
// it turns into warnings.
package report

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	hostdomain "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	keyConflicts              = "conflicts"
	keyUnverified             = "unverified-changes"
	keyCaseClash              = "case-clash"
	keyUploadReservationsFull = "unfinished-uploads"
	keyStorageFull            = "storage-full"
	keyRejected               = "storage-rejected"
	keyOtherIdentity          = "other-identity"

	textOtherIdentity = "This vault was synced with another identity, so it is synced again with the current one."
	textReadOnly      = "the account is read-only"
)

// SubscriptionReader reads the subscription of the account from the server.
type SubscriptionReader interface {
	Execute(ctx context.Context) (domain.State, error)
}

// Reporter raises and clears the warnings of the passes over the synced vaults.
type Reporter struct {
	health          ports.Health
	subscription    SubscriptionReader
	accountPluginID string
}

// NewReporter returns the warnings over the health items of the plugin and the subscription of the account.
// accountPluginID is the id of Numen Account, which the warning of a missing subscription offers to turn on.
func NewReporter(health ports.Health, subscription SubscriptionReader, accountPluginID string) *Reporter {
	return &Reporter{health: health, subscription: subscription, accountPluginID: accountPluginID}
}

func getKey(key string, id hostdomain.VaultID) string { return healthkey.Create(key, string(id)) }

func (r *Reporter) raise(ctx context.Context, key, text string) error {
	return r.raiseAt(ctx, key, text, health.Warning)
}

func (r *Reporter) raiseAt(ctx context.Context, key, text string, severity health.Severity) error {
	return r.health.Report(ctx, health.Item{Key: key, Severity: severity, Text: text, Detail: "", Action: nil})
}

// RaiseOtherIdentity warns that the vault was synced with another identity and is synced again with this one.
func (r *Reporter) RaiseOtherIdentity(ctx context.Context, id hostdomain.VaultID) error {
	return r.raise(ctx, getKey(keyOtherIdentity, id), textOtherIdentity)
}

// Settle turns an error of the server that the person can act on into its warning and returns nil, or
// subscription.ErrWritesRefused for an account whose writes are restricted. Any other error is returned as it is.
func (r *Reporter) Settle(ctx context.Context, id hostdomain.VaultID, err error) error {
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
		return r.raiseAt(ctx, getKey(keyStorageFull, id), "Cloud storage is full: changes stay on this device", health.Error)
	case errors.As(err, &restricted):
		item := health.Item{
			Key: domain.RefusedKey, Severity: health.Error, Text: domain.GetRefusedText(textReadOnly), Detail: domain.GetRestrictedDetail(restricted.ReasonCode), Action: nil,
		}
		if err := r.health.Report(ctx, item); err != nil {
			return err
		}
		return domain.ErrWritesRefused
	case errors.Is(err, transfer.ErrWriteNotAllowed):
		action := health.EnablePlugin(r.accountPluginID, domain.EnableAccountTitle)
		return r.health.Report(ctx, health.Item{Key: domain.WarningKey, Severity: health.Error, Text: r.getRefusedText(ctx), Detail: "", Action: action})
	case errors.As(err, &pending):
		return r.raise(ctx, getKey(share.RotationPendingKey, id), share.GetRotationPendingText(pending.Folders))
	case errors.As(err, &notReady):
		return nil
	}
	return err
}

// Report raises the warnings of what a pass over the vault found and clears those of what it did not. The warning of the
// subscription stays: a pass ends well without a subscription too.
func (r *Reporter) Report(ctx context.Context, id hostdomain.VaultID, found ports.PassFindings) error {
	for _, key := range []string{keyUploadReservationsFull, keyStorageFull, keyOtherIdentity} {
		if err := r.health.Clear(ctx, getKey(key, id)); err != nil {
			return err
		}
	}
	if err := r.toggle(ctx, getKey(keyConflicts, id), found.Conflicts, GetConflictText(found.Conflicts)); err != nil {
		return err
	}
	if err := r.toggleClashes(ctx, id, found); err != nil {
		return err
	}
	if err := r.reportFailures(ctx, getKey(keyRejected, id), found.Failures); err != nil {
		return err
	}
	return r.toggle(ctx, getKey(keyUnverified, id), found.Unverified, "Some changes of your other computers could not be verified")
}

// ClearRefused clears the warning that the server refuses the writes of the account.
func (r *Reporter) ClearRefused(ctx context.Context) error {
	return r.health.Clear(ctx, domain.RefusedKey)
}

func (r *Reporter) toggleClashes(ctx context.Context, id hostdomain.VaultID, found ports.PassFindings) error {
	if !found.IsClashKnown {
		return nil
	}
	return r.toggle(ctx, getKey(keyCaseClash, id), found.Clashes, GetCaseClashText(found.Clashes))
}

func (r *Reporter) toggle(ctx context.Context, key string, count int, text string) error {
	if count == 0 {
		return r.health.Clear(ctx, key)
	}
	return r.raise(ctx, key, text)
}

func (r *Reporter) getRefusedText(ctx context.Context) string {
	state, err := r.subscription.Execute(ctx)
	if err == nil {
		if text := domain.GetWarningText(state); text != "" {
			return text
		}
	}
	return domain.GetWarningText(domain.State{
		Phase: domain.PhaseNone, PeriodEnd: time.Time{}, WritesEnd: time.Time{}, DeleteAt: time.Time{},
		PlanID: "", QuotaBytes: 0, UsedBytes: 0, IsCanceled: false, Role: domain.RoleNone, Actions: nil,
	})
}

func (r *Reporter) reportFailures(ctx context.Context, key string, failures []vaultlink.UploadFailure) error {
	if len(failures) == 0 {
		return r.health.Clear(ctx, key)
	}
	lines := make([]string, len(failures))
	for i, failure := range failures {
		lines[i] = failure.Path + ": " + failure.Reason
	}
	return r.health.Report(ctx, health.Item{
		Key: key, Severity: health.Warning, Text: GetRejectedText(len(failures)), Detail: truncate(strings.Join(lines, "\n"), health.MaxDetailLength), Action: nil,
	})
}

func truncate(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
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

// GetRejectedText is what the warning of files whose body the storage rejected says.
func GetRejectedText(count int) string {
	if count == 1 {
		return "1 file is not synced: the cloud storage rejected it"
	}
	return fmt.Sprintf("%d files are not synced: the cloud storage rejected them", count)
}
