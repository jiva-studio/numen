// Package round runs one round of the sync loop: a pass over every connected vault, or over the one vault that
// changed, and the warnings of how the passes ended.
package round

import (
	"context"
	"errors"
	"slices"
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

// Round runs the passes of one round and keeps what they found: whether
// the server refused the writes of one of them, the failed pass the server refused to keep its limits, warned of once
// the wait before the next pass is known, and the longest wait that a server that limits the calls named for any
// failed pass.
type Round struct {
	pass       Pass
	host       ports.Host
	links      ports.Links
	warn       Warner
	report     func(ctx context.Context, vault domain.VaultID, err error)
	warnings   warnings
	isRefused  bool
	limited    *failure
	retryAfter time.Duration
}

// NewRound returns a round over the dependencies whose passes send.
func NewRound(deps Deps) *Round {
	return &Round{
		pass: deps.Pass, host: deps.Host, links: deps.Links, warn: deps.Warn, report: deps.Report,
		warnings: warnings{health: deps.Health, describe: deps.Describe, contact: deps.Contact}, isRefused: false, limited: nil, retryAfter: 0,
	}
}

// failure is the error of the pass over one vault. A vault that is not known has an empty ID.
type failure struct {
	vault domain.Vault
	err   error
}

func (r *Round) begin() {
	r.isRefused, r.limited, r.retryAfter = false, nil, 0
}

// IsRefused reports whether the server refused the writes of a pass of the round.
func (r *Round) IsRefused() bool { return r.isRefused }

// GetRetryAfter returns the longest wait a server that limits the calls named for a failed pass of the round.
func (r *Round) GetRetryAfter() time.Duration { return r.retryAfter }

// RaiseLimited warns of the failed pass the server refused to keep its limits, with wait as the time before the next pass.
func (r *Round) RaiseLimited(ctx context.Context, wait time.Duration) error {
	if r.limited == nil {
		return nil
	}
	return r.warnings.raiseFailed(ctx, r.limited.vault, sessiondomain.RateLimitedError{RetryAfter: wait, Cause: r.limited.err})
}

// PassAll starts a round whose passes send or only pull, passes over every vault until the server limits one, and reports whether the round failed.
func (r *Round) PassAll(ctx context.Context, isSending bool) (bool, error) {
	r.begin()
	vaults, err := r.host.GetVaults(ctx)
	if err != nil {
		return r.finish(ctx, &failure{vault: domain.Vault{}, err: err}, false)
	}
	var failed []failure
	isConnected := false
	for _, vault := range vaults {
		isPassed, err := r.passVault(ctx, vault.ID, isSending)
		isConnected = isConnected || isPassed
		if err != nil {
			failed = append(failed, failure{vault: vault, err: err})
		}
		if getRetryAfter(err) > 0 {
			break
		}
	}
	isFailed, err := r.finish(ctx, r.pick(ctx, failed), isConnected)
	if err != nil || isFailed || r.isRefused {
		return isFailed, err
	}
	return false, r.warnings.health.Clear(ctx, subscriptiondomain.RefusedKey)
}

// PassOne starts a round whose passes send or only pull, passes over the vault and reports whether the round failed.
func (r *Round) PassOne(ctx context.Context, id domain.VaultID, isSending bool) (bool, error) {
	r.begin()
	isConnected, err := r.passVault(ctx, id, isSending)
	if err == nil {
		return r.finish(ctx, nil, isConnected)
	}
	named := domain.Vault{ID: id, Name: "", Path: "", ManagedBy: ""}
	if vaults, listErr := r.host.GetVaults(ctx); listErr == nil {
		if at := slices.IndexFunc(vaults, func(vault domain.Vault) bool { return vault.ID == id }); at >= 0 {
			named = vaults[at]
		}
	}
	return r.finish(ctx, r.pick(ctx, []failure{{vault: named, err: err}}), isConnected)
}

func (r *Round) pick(ctx context.Context, failed []failure) *failure {
	var picked *failure
	for i := range failed {
		r.report(ctx, failed[i].vault.ID, failed[i].err)
		r.retryAfter = max(r.retryAfter, getRetryAfter(failed[i].err))
		if picked == nil || (isUnreachable(failed[i].err) && !isUnreachable(picked.err)) {
			picked = &failed[i]
		}
	}
	return picked
}

func getRetryAfter(err error) time.Duration {
	limited, _ := errors.AsType[sessiondomain.RateLimitedError](err)
	return min(limited.RetryAfter, longestRetryAfter)
}

func isUnreachable(err error) bool {
	return errors.Is(err, sessiondomain.ErrUnreachable)
}

func (r *Round) passVault(ctx context.Context, id domain.VaultID, isSending bool) (bool, error) {
	link, err := r.links.ReadLink(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return false, nil
	}
	if err == nil && link.Kind == vaultlink.KindReceived {
		switch err := r.pass.Execute(ctx, id); {
		case err == nil:
			r.warnings.record(nil)
		case !errors.Is(err, share.ErrEnded) && !errors.Is(err, vaultlink.ErrNotConnected) && !errors.Is(err, ports.ErrPassCanceled):
			return false, err
		}
		return false, nil
	}
	err = r.runPass(ctx, id, isSending)
	if errors.Is(err, vaultlink.ErrNotConnected) || errors.Is(err, ports.ErrPassCanceled) {
		return false, nil
	}
	if errors.Is(err, subscriptiondomain.ErrWritesRefused) {
		r.isRefused = true
		return true, nil
	}
	return true, err
}

func (r *Round) runPass(ctx context.Context, id domain.VaultID, isSending bool) error {
	if isSending {
		return r.pass.Execute(ctx, id)
	}
	return r.pass.Pull(ctx, id)
}

func (r *Round) finish(ctx context.Context, failed *failure, isConnected bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if failed == nil && isConnected {
		if err := r.warn.Execute(ctx); err != nil {
			r.report(ctx, "", err)
			failed = &failure{vault: domain.Vault{}, err: err}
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
		r.limited = failed
		r.retryAfter = max(r.retryAfter, getRetryAfter(failed.err))
		return true, nil
	}
	return true, r.warnings.raiseFailed(ctx, failed.vault, failed.err)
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
