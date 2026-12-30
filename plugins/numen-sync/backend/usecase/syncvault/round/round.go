// Package round runs the passes of the sync loop over single vaults and keeps the health warnings of how they
// ended.
package round

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/syncphase"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	keyUnreachable = "server-unreachable"
	keyFailed      = "sync-failed"

	maxDetail  = 500
	maxName    = 60
	textFailed = "health.syncFailed"
)

// longestRetryAfter is the longest Retry-After of a server that limits the calls the loop honors.
const longestRetryAfter = 5 * time.Minute

// Pass is one pass over one vault. Execute pulls and sends, Pull only pulls.
type Pass interface {
	Execute(ctx context.Context, id domain.VaultID) error
	Pull(ctx context.Context, id domain.VaultID) error
}

// Warner tells what the subscription means for the changes.
type Warner interface {
	Execute(ctx context.Context) error
}

// Health keeps the health items of the plugin and reports whether one is raised.
type Health interface {
	ports.Health
	IsRaised(key string) bool
}

// Contact keeps how the last call to the sync server ended: nil when the server answered.
type Contact interface {
	Record(err error)
}

// Deps are what a round needs. Describe gives the detail of the warning of a failed pass, as a key of the locale files
// with its params or as a plain text, and Report logs the error
// of a pass. Contact is optional: a round that reached the server, or found it away, records so there.
type Deps struct {
	Pass     Pass
	Host     ports.Host
	Links    ports.Links
	Health   Health
	Warn     Warner
	Describe func(err error) (detail string, params map[string]string)
	Report   func(ctx context.Context, vault domain.VaultID, err error)
	Contact  Contact
}

// Round runs vault passes and tracks their health warnings and refusal state.
type Round struct {
	pass     Pass
	host     ports.Host
	links    ports.Links
	warn     Warner
	report   func(ctx context.Context, vault domain.VaultID, err error)
	warnings warnings
	mu       sync.Mutex
	failed   map[domain.VaultID]failure
}

// NewRound returns a round over the dependencies whose passes send.
func NewRound(deps Deps) *Round {
	return &Round{
		pass: deps.Pass, host: deps.Host, links: deps.Links, warn: deps.Warn, report: deps.Report,
		warnings: warnings{health: deps.Health, describe: deps.Describe, contact: deps.Contact},
		mu:       sync.Mutex{},
		failed:   map[domain.VaultID]failure{},
	}
}

// failure is the error of the pass over one vault. A vault that is not known has an empty ID.
type failure struct {
	vault domain.Vault
	err   error
}

// GetFailure returns why the last pass over the vault failed, as Describe says it, empty when it did not fail.
func (r *Round) GetFailure(id domain.VaultID) syncphase.Failure {
	r.mu.Lock()
	defer r.mu.Unlock()
	failed, isFailed := r.failed[id]
	if !isFailed {
		return syncphase.Failure{Text: "", Params: nil}
	}
	text, params := r.warnings.describe(failed.err)
	return syncphase.Failure{Text: text, Params: params}
}

// RaiseVaultLimited warns of a pass the server refused to keep its limits, with wait as the time before the next pass.
func (r *Round) RaiseVaultLimited(ctx context.Context, limited ports.LimitedPass, wait time.Duration) error {
	return r.warnings.raiseFailed(ctx, limited.Vault, sessiondomain.RateLimitedError{RetryAfter: wait, Cause: limited.Err})
}

// ClearRefused clears the refused-writes health warning.
func (r *Round) ClearRefused(ctx context.Context) error {
	return r.warnings.health.Clear(ctx, subscriptiondomain.RefusedKey)
}

// ListVaults returns the vaults known to the host. When listing fails, it reports the failure warning and returns isFailed.
func (r *Round) ListVaults(ctx context.Context) ([]domain.Vault, bool, error) {
	vaults, err := r.host.GetVaults(ctx)
	if err == nil {
		if err := pruneRemovedFailures(ctx, r, vaults); err != nil {
			return nil, false, err
		}
		return vaults, false, nil
	}
	outcome, finishErr := finishVault(ctx, r, "", &failure{vault: domain.Vault{ID: "", Name: "", Path: "", ManagedBy: ""}, err: err}, false, false)
	return nil, outcome.IsFailed, finishErr
}

// PassVault runs one pass over one vault and returns its outcome. When isReading is set, a pass that succeeded over a
// connected vault then reads what the subscription means for the changes.
func (r *Round) PassVault(ctx context.Context, vault domain.Vault, isSending, isReading bool) (ports.PassOutcome, error) {
	isConnected, isRefused, err := r.passVault(ctx, vault.ID, isSending)
	if err == nil {
		var failed *failure
		if isConnected && isReading {
			failed = readSubscription(ctx, r)
		}
		return finishVault(ctx, r, vault.ID, failed, isConnected, isRefused)
	}
	if vault.Name == "" {
		vault = resolveVault(ctx, r, vault.ID)
	}
	r.report(ctx, vault.ID, err)
	failed := failure{vault: vault, err: err}
	return finishVault(ctx, r, vault.ID, &failed, isConnected, isRefused)
}

// ReadSubscription reads what the subscription means for the changes and returns how the read ended as the outcome of a
// pass over no vault. The read is due once per round of passes over every vault that reached a connected vault and in
// which no vault failed. A read that is not due runs only while the warning of the subscription is raised; its failure is
// logged and fails no round.
func (r *Round) ReadSubscription(ctx context.Context, isDue bool) (ports.PassOutcome, error) {
	if isDue {
		return finishVault(ctx, r, "", readSubscription(ctx, r), true, false)
	}
	outcome := ports.PassOutcome{IsFailed: false, IsRefused: false, IsConnected: false, RetryAfter: 0, Limited: nil}
	if !r.warnings.health.IsRaised(subscriptiondomain.WarningKey) {
		return outcome, ctx.Err()
	}
	if failed := readSubscription(ctx, r); failed != nil {
		outcome.RetryAfter = getRetryAfter(failed.err)
	}
	return outcome, ctx.Err()
}

func (r *Round) passVault(ctx context.Context, id domain.VaultID, isSending bool) (bool, bool, error) {
	link, err := r.links.ReadLink(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return false, false, nil
	}
	if err == nil && link.Kind == vaultlink.KindReceived {
		switch err := r.pass.Execute(ctx, id); {
		case err == nil:
			r.warnings.record(nil)
		case !errors.Is(err, share.ErrEnded) && !errors.Is(err, vaultlink.ErrNotConnected) && !errors.Is(err, ports.ErrPassCanceled):
			return false, false, err
		}
		return false, false, nil
	}
	err = runPass(ctx, r.pass, id, isSending)
	if errors.Is(err, vaultlink.ErrNotConnected) || errors.Is(err, ports.ErrPassCanceled) {
		return false, false, nil
	}
	if errors.Is(err, subscriptiondomain.ErrWritesRefused) {
		return true, true, nil
	}
	return true, false, err
}

func resolveVault(ctx context.Context, r *Round, id domain.VaultID) domain.Vault {
	named := domain.Vault{ID: id, Name: "", Path: "", ManagedBy: ""}
	if vaults, listErr := r.host.GetVaults(ctx); listErr == nil {
		if at := slices.IndexFunc(vaults, func(vault domain.Vault) bool { return vault.ID == id }); at >= 0 {
			named = vaults[at]
		}
	}
	return named
}

func pruneRemovedFailures(ctx context.Context, r *Round, vaults []domain.Vault) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	present := make(map[domain.VaultID]struct{}, len(vaults))
	for _, vault := range vaults {
		present[vault.ID] = struct{}{}
	}
	isPruned := false
	for id := range r.failed {
		if _, isPresent := present[id]; !isPresent {
			delete(r.failed, id)
			isPruned = true
		}
	}
	if !isPruned && len(vaults) > 0 {
		return nil
	}
	return raiseRemainingFailures(ctx, r)
}

func raiseRemainingFailures(ctx context.Context, r *Round) error {
	ids := slices.Sorted(maps.Keys(r.failed))
	if !slices.ContainsFunc(ids, func(id domain.VaultID) bool { return isUnreachable(r.failed[id].err) }) {
		if err := r.warnings.health.Clear(ctx, keyUnreachable); err != nil {
			return err
		}
	}
	at := slices.IndexFunc(ids, func(id domain.VaultID) bool { return !isUnreachable(r.failed[id].err) })
	if at < 0 {
		return r.warnings.health.Clear(ctx, keyFailed)
	}
	failed := r.failed[ids[at]]
	return r.warnings.raiseFailed(ctx, failed.vault, failed.err)
}

func runPass(ctx context.Context, pass Pass, id domain.VaultID, isSending bool) error {
	if isSending {
		return pass.Execute(ctx, id)
	}
	return pass.Pull(ctx, id)
}

func getRetryAfter(err error) time.Duration {
	limited, _ := errors.AsType[sessiondomain.RateLimitedError](err)
	return min(limited.RetryAfter, longestRetryAfter)
}

func isUnreachable(err error) bool {
	return errors.Is(err, sessiondomain.ErrUnreachable)
}

func finishVault(ctx context.Context, r *Round, id domain.VaultID, failed *failure, isConnected, isRefused bool) (ports.PassOutcome, error) {
	if err := ctx.Err(); err != nil {
		return ports.PassOutcome{IsFailed: false, IsRefused: false, IsConnected: false, RetryAfter: 0, Limited: nil}, err
	}
	if failed == nil {
		return finishVaultSuccess(ctx, r, id, isConnected, isRefused)
	}
	return finishVaultFailure(ctx, r, id, failed, isRefused)
}

func readSubscription(ctx context.Context, r *Round) *failure {
	if ctx.Err() != nil {
		return nil
	}
	if err := r.warn.Execute(ctx); err != nil {
		r.report(ctx, "", err)
		return &failure{vault: domain.Vault{ID: "", Name: "", Path: "", ManagedBy: ""}, err: err}
	}
	return nil
}

func finishVaultSuccess(ctx context.Context, r *Round, id domain.VaultID, isConnected, isRefused bool) (ports.PassOutcome, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id != "" {
		delete(r.failed, id)
	}
	if isConnected {
		r.warnings.record(nil)
	}
	outcome := ports.PassOutcome{IsFailed: false, IsRefused: isRefused, IsConnected: isConnected, RetryAfter: 0, Limited: nil}
	return outcome, raiseRemainingFailures(ctx, r)
}

func finishVaultFailure(ctx context.Context, r *Round, id domain.VaultID, failed *failure, isRefused bool) (ports.PassOutcome, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id != "" {
		r.failed[id] = *failed
	}
	retryAfter := getRetryAfter(failed.err)
	if isUnreachable(failed.err) {
		r.warnings.record(failed.err)
		err := r.warnings.health.Report(ctx, health.Item{Key: keyUnreachable, Text: "health.serverUnreachable", Detail: "", Action: nil, Severity: health.Warning})
		return ports.PassOutcome{IsFailed: true, IsRefused: isRefused, IsConnected: false, RetryAfter: retryAfter, Limited: nil}, err
	}
	if errors.As(failed.err, new(sessiondomain.RateLimitedError)) {
		limited := &ports.LimitedPass{Vault: failed.vault, Err: failed.err}
		return ports.PassOutcome{IsFailed: true, IsRefused: isRefused, IsConnected: false, RetryAfter: retryAfter, Limited: limited}, nil
	}
	err := r.warnings.raiseFailed(ctx, failed.vault, failed.err)
	return ports.PassOutcome{IsFailed: true, IsRefused: isRefused, IsConnected: false, RetryAfter: retryAfter, Limited: nil}, err
}

func (w warnings) record(err error) {
	if w.contact != nil {
		w.contact.Record(err)
	}
}

// warnings raises and clears the warnings of a failed round, and records whether the round reached the server.
type warnings struct {
	health   Health
	describe func(err error) (detail string, params map[string]string)
	contact  Contact
}

func (w warnings) raiseFailed(ctx context.Context, vault domain.Vault, err error) error {
	detail, detailParams := w.describe(err)
	text, params := textFailed, map[string]string{}
	maps.Copy(params, detailParams)
	if name := vault.Name; name != "" {
		text, params["vault"] = "health.vaultSyncFailed", healthkey.TruncateText(name, maxName)
	}
	return w.health.Report(ctx, health.Item{Key: keyFailed, Text: text, Detail: healthkey.TruncateText(detail, maxDetail), Params: params, Action: nil, Severity: health.Warning})
}
