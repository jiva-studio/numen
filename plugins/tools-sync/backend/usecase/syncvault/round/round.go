// Package round runs one round of the sync loop: a pass over every connected vault, or over the one vault that
// changed, and the warnings of how the passes ended.
package round

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	keyUnreachable = "server-unreachable"
	keyFailed      = "sync-failed"

	maxDetail  = 500
	maxName    = 60
	textFailed = "Could not sync a vault"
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

// Contact keeps how the last call to the sync server ended: nil when the server answered.
type Contact interface {
	Record(err error)
}

// Deps are what a round needs. Describe gives the detail of the warning of a failed pass, and Report logs the error
// of a pass. Contact is optional: a round that reached the server, or found it away, records so there.
type Deps struct {
	Pass     Pass
	Host     ports.Host
	Links    ports.Links
	Health   ports.Health
	Warn     Warner
	Describe func(err error) string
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
	last     ports.PassOutcome
	failed   map[domain.VaultID]failure
}

// NewRound returns a round over the dependencies whose passes send.
func NewRound(deps Deps) *Round {
	return &Round{
		pass: deps.Pass, host: deps.Host, links: deps.Links, warn: deps.Warn, report: deps.Report,
		warnings: warnings{health: deps.Health, describe: deps.Describe, contact: deps.Contact},
		mu:       sync.Mutex{},
		last:     ports.PassOutcome{IsFailed: false, IsRefused: false, RetryAfter: 0, Limited: nil},
		failed:   map[domain.VaultID]failure{},
	}
}

// failure is the error of the pass over one vault. A vault that is not known has an empty ID.
type failure struct {
	vault domain.Vault
	err   error
}

// IsRefused reports whether the server refused the writes of a pass of the round.
func (r *Round) IsRefused() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last.IsRefused
}

// GetRetryAfter returns the longest wait a server that limits the calls named for a failed pass of the round.
func (r *Round) GetRetryAfter() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last.RetryAfter
}

// RaiseLimited warns of the failed pass the server refused to keep its limits, with wait as the time before the next pass.
func (r *Round) RaiseLimited(ctx context.Context, wait time.Duration) error {
	r.mu.Lock()
	limited := r.last.Limited
	r.mu.Unlock()
	if limited == nil {
		return nil
	}
	return r.warnings.raiseFailed(ctx, limited.Vault, sessiondomain.RateLimitedError{RetryAfter: wait, Cause: limited.Err})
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
		pruneRemovedFailures(r, vaults)
		return vaults, false, nil
	}
	outcome, finishErr := finishVault(ctx, r, &failure{vault: domain.Vault{ID: "", Name: "", Path: "", ManagedBy: ""}, err: err}, false, false)
	return nil, outcome.IsFailed, finishErr
}

// PassVault runs one pass over one vault and returns its outcome.
func (r *Round) PassVault(ctx context.Context, vault domain.Vault, isSending bool) (ports.PassOutcome, error) {
	isConnected, isRefused, err := r.passVault(ctx, vault.ID, isSending)
	if err == nil {
		clearFailure(r, vault.ID)
		return finishVault(ctx, r, nil, isConnected, isRefused)
	}
	if vault.Name == "" {
		vault = resolveVault(ctx, r, vault.ID)
	}
	r.report(ctx, vault.ID, err)
	failed := failure{vault: vault, err: err}
	recordFailure(r, vault.ID, failed)
	return finishVault(ctx, r, &failed, isConnected, isRefused)
}

// PassAll starts a round whose passes send or only pull, passes over every vault until the server limits one, and reports whether the round failed.
func (r *Round) PassAll(ctx context.Context, isSending bool) (bool, error) {
	resetLastOutcome(r)
	vaults, err := r.host.GetVaults(ctx)
	if err != nil {
		return r.finish(ctx, &failure{vault: domain.Vault{ID: "", Name: "", Path: "", ManagedBy: ""}, err: err}, false)
	}
	var failed []failure
	isConnected := false
	for _, vault := range vaults {
		isPassed, isRefused, err := r.passVault(ctx, vault.ID, isSending)
		isConnected = isConnected || isPassed
		if isRefused {
			setLastRefused(r)
		}
		if err != nil {
			failed = append(failed, failure{vault: vault, err: err})
		}
		if getRetryAfter(err) > 0 {
			break
		}
	}
	isFailed, err := r.finish(ctx, r.pick(ctx, failed), isConnected)
	if err != nil || isFailed || r.IsRefused() {
		return isFailed, err
	}
	return false, r.warnings.health.Clear(ctx, subscriptiondomain.RefusedKey)
}

// PassOne starts a round whose passes send or only pull, passes over the vault and reports whether the round failed.
func (r *Round) PassOne(ctx context.Context, id domain.VaultID, isSending bool) (bool, error) {
	resetLastOutcome(r)
	isConnected, isRefused, err := r.passVault(ctx, id, isSending)
	if isRefused {
		setLastRefused(r)
	}
	if err == nil {
		return r.finish(ctx, nil, isConnected)
	}
	named := resolveVault(ctx, r, id)
	return r.finish(ctx, r.pick(ctx, []failure{{vault: named, err: err}}), isConnected)
}

func (r *Round) pick(ctx context.Context, failed []failure) *failure {
	var picked *failure
	var retryAfter time.Duration
	for i := range failed {
		r.report(ctx, failed[i].vault.ID, failed[i].err)
		retryAfter = max(retryAfter, getRetryAfter(failed[i].err))
		if picked == nil || (isUnreachable(failed[i].err) && !isUnreachable(picked.err)) {
			picked = &failed[i]
		}
	}
	r.mu.Lock()
	r.last.RetryAfter = max(r.last.RetryAfter, retryAfter)
	r.mu.Unlock()
	return picked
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

func (r *Round) finish(ctx context.Context, failed *failure, isConnected bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if failed == nil && isConnected {
		if err := r.warn.Execute(ctx); err != nil {
			r.report(ctx, "", err)
			failed = &failure{vault: domain.Vault{ID: "", Name: "", Path: "", ManagedBy: ""}, err: err}
		}
	}
	if failed == nil {
		if isConnected {
			r.warnings.record(nil)
		}
		return false, r.warnings.clear(ctx)
	}
	if isUnreachable(failed.err) {
		r.warnings.record(failed.err)
		return true, r.warnings.health.Report(ctx, health.Item{Key: keyUnreachable, Text: "Could not reach the sync server", Detail: "", Action: nil, Severity: health.Warning})
	}
	if errors.As(failed.err, new(sessiondomain.RateLimitedError)) {
		r.mu.Lock()
		r.last.Limited = &ports.LimitedPass{Vault: failed.vault, Err: failed.err}
		r.last.RetryAfter = max(r.last.RetryAfter, getRetryAfter(failed.err))
		r.mu.Unlock()
		return true, nil
	}
	return true, r.warnings.raiseFailed(ctx, failed.vault, failed.err)
}

func resetLastOutcome(r *Round) {
	r.mu.Lock()
	r.last = ports.PassOutcome{IsFailed: false, IsRefused: false, RetryAfter: 0, Limited: nil}
	r.mu.Unlock()
}

func setLastRefused(r *Round) {
	r.mu.Lock()
	r.last.IsRefused = true
	r.mu.Unlock()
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

func recordFailure(r *Round, id domain.VaultID, failed failure) {
	r.mu.Lock()
	r.failed[id] = failed
	r.mu.Unlock()
}

func clearFailure(r *Round, id domain.VaultID) {
	r.mu.Lock()
	delete(r.failed, id)
	r.mu.Unlock()
}

func pruneRemovedFailures(r *Round, vaults []domain.Vault) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.failed) == 0 {
		return
	}
	present := make(map[domain.VaultID]struct{}, len(vaults))
	for _, vault := range vaults {
		present[vault.ID] = struct{}{}
	}
	for id := range r.failed {
		if _, isPresent := present[id]; !isPresent {
			delete(r.failed, id)
		}
	}
}

func hasFailures(r *Round) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.failed) > 0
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

func finishVault(ctx context.Context, r *Round, failed *failure, isConnected, isRefused bool) (ports.PassOutcome, error) {
	if err := ctx.Err(); err != nil {
		return ports.PassOutcome{IsFailed: false, IsRefused: false, RetryAfter: 0, Limited: nil}, err
	}
	if failed == nil && isConnected {
		if err := r.warn.Execute(ctx); err != nil {
			r.report(ctx, "", err)
			failed = &failure{vault: domain.Vault{ID: "", Name: "", Path: "", ManagedBy: ""}, err: err}
		}
	}
	if failed == nil {
		return finishVaultSuccess(ctx, r, isConnected, isRefused)
	}
	return finishVaultFailure(ctx, r, failed, isRefused)
}

func finishVaultSuccess(ctx context.Context, r *Round, isConnected, isRefused bool) (ports.PassOutcome, error) {
	if isConnected {
		r.warnings.record(nil)
	}
	outcome := ports.PassOutcome{IsFailed: false, IsRefused: isRefused, RetryAfter: 0, Limited: nil}
	if hasFailures(r) {
		return outcome, nil
	}
	return outcome, r.warnings.clear(ctx)
}

func finishVaultFailure(ctx context.Context, r *Round, failed *failure, isRefused bool) (ports.PassOutcome, error) {
	retryAfter := getRetryAfter(failed.err)
	if isUnreachable(failed.err) {
		r.warnings.record(failed.err)
		err := r.warnings.health.Report(ctx, health.Item{Key: keyUnreachable, Text: "Could not reach the sync server", Detail: "", Action: nil, Severity: health.Warning})
		return ports.PassOutcome{IsFailed: true, IsRefused: isRefused, RetryAfter: retryAfter, Limited: nil}, err
	}
	if errors.As(failed.err, new(sessiondomain.RateLimitedError)) {
		limited := &ports.LimitedPass{Vault: failed.vault, Err: failed.err}
		return ports.PassOutcome{IsFailed: true, IsRefused: isRefused, RetryAfter: retryAfter, Limited: limited}, nil
	}
	err := r.warnings.raiseFailed(ctx, failed.vault, failed.err)
	return ports.PassOutcome{IsFailed: true, IsRefused: isRefused, RetryAfter: retryAfter, Limited: nil}, err
}

func (w warnings) record(err error) {
	if w.contact != nil {
		w.contact.Record(err)
	}
}

// warnings raises and clears the warnings of a failed round, and records whether the round reached the server.
type warnings struct {
	health   ports.Health
	describe func(err error) string
	contact  Contact
}

func (w warnings) raiseFailed(ctx context.Context, vault domain.Vault, err error) error {
	text := textFailed
	if name := vault.Name; name != "" {
		text = "Could not sync the vault «" + truncate(name, maxName) + "»"
	}
	return w.health.Report(ctx, health.Item{Key: keyFailed, Text: text, Detail: truncate(w.describe(err), maxDetail), Action: nil, Severity: health.Warning})
}

func (w warnings) clear(ctx context.Context) error {
	for _, key := range []string{keyUnreachable, keyFailed} {
		if err := w.health.Clear(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

func truncate(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}
