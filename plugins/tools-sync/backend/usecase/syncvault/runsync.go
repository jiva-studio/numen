package syncvault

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
)

// Warner tells what the subscription means for the changes.
type Warner interface {
	Execute(ctx context.Context) error
}

// Pass is one pass over one vault. Execute pulls and sends, Pull only pulls. Both return subscription.ErrWritesRefused
// when changes of the vault stay unsent because the server refuses the writes of the account.
type Pass interface {
	Execute(ctx context.Context, id domain.VaultID) error
	Pull(ctx context.Context, id domain.VaultID) error
}

// RunDeps are what the loop needs. Interval is read before each wait. Changed names a vault whose files changed, and
// Hinted a vault the server has changes of. Jitter picks the random part of a wait after a failed pass.
type RunDeps struct {
	Pass     Pass
	Host     ports.Host
	State    ports.Links
	Health   ports.Health
	Clock    ports.Clock
	Jitter   ports.Jitter
	Warn     Warner
	Interval func() time.Duration
	Changed  <-chan domain.VaultID
	Hinted   <-chan domain.VaultID
	Describe func(err error) string
	Report   func(ctx context.Context, vault domain.VaultID, err error)
}

// MaxBackoff is the longest wait after failed passes.
const MaxBackoff = 30 * time.Minute

// longestRetryAfter is the longest Retry-After of a server that limits the calls the loop honors.
const longestRetryAfter = 5 * time.Minute

// RunSync passes over every connected vault at an interval, and at once over a vault whose files changed or that the
// server has changes of. After a failed pass the wait doubles from the interval up to MaxBackoff, picked at random
// from its upper half; a pass that succeeds or a change of files ends that, and a hint of the server waits for it.
// A server that limits the calls is not called before the wait it named, up to five minutes, a change of files included.
// While the server refuses the writes of the account, the loop keeps the interval, and the passes send again after the
// same backoff and only pull before it.
type RunSync struct {
	deps  RunDeps
	round round
}

// NewRunSync returns the use case over the dependencies.
func NewRunSync(deps RunDeps) *RunSync {
	return &RunSync{deps: deps, round: round{isSending: true, isRefused: false, limited: nil, retryAfter: 0}}
}

// Execute runs until ctx ends and returns its error. A server that is away raises a warning and the loop waits longer
// after each failed pass.
func (u *RunSync) Execute(ctx context.Context) error {
	err := u.runLoop(ctx)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

// schedule is when the loop passes over every vault next, how many passes in a row failed, how many rounds in a row
// had their writes refused and when the passes send again, and until when a server that limits the calls asked for no pass.
type schedule struct {
	next     time.Time
	failures int
	refusals int
	sendAt   time.Time
	retryAt  time.Time
}

// round is what the passes of one round of the loop may do and what they found: whether they send, whether the
// server refused the writes of one of them, and the failed pass the server refused to keep its limits, reported once
// the wait before the next pass is known, and the longest wait that a server that limits the calls named for any failed pass.
type round struct {
	isSending  bool
	isRefused  bool
	limited    *failure
	retryAfter time.Duration
}

func (u *RunSync) runLoop(ctx context.Context) error {
	plan := schedule{next: time.Time{}, failures: 0, refusals: 0, sendAt: time.Time{}, retryAt: time.Time{}}
	id, kind := domain.VaultID(""), wakeTimer
	for {
		var err error
		if plan, err = u.runRound(ctx, plan, id, kind); err != nil {
			return err
		}
		if err := u.waitRetryAfter(ctx, plan.retryAt); err != nil {
			return err
		}
		if id, kind, err = u.wait(ctx, plan.next, plan.failures > 0); err != nil {
			return err
		}
	}
}

func (u *RunSync) runRound(ctx context.Context, plan schedule, id domain.VaultID, kind wakeKind) (schedule, error) {
	u.round = round{isSending: plan.refusals == 0 || !u.deps.Clock.Now().Before(plan.sendAt), isRefused: false, limited: nil, retryAfter: 0}
	var isFailed bool
	var err error
	if kind == wakeTimer {
		isFailed, err = u.passAll(ctx)
	} else {
		if kind == wakeChange && plan.failures > 0 {
			plan = u.reschedule(plan, false)
		}
		isFailed, err = u.passOne(ctx, id)
	}
	if err != nil {
		return plan, err
	}
	if kind == wakeTimer || isFailed {
		plan = u.reschedule(plan, isFailed)
	}
	if limited := u.round.limited; limited != nil {
		wait := plan.next.Sub(u.deps.Clock.Now())
		if err := u.raiseFailed(ctx, limited.vault, sessiondomain.RateLimitedError{RetryAfter: wait, Cause: limited.err}); err != nil {
			return plan, err
		}
	}
	return u.countRefusals(plan, kind == wakeTimer && !isFailed), nil
}

func (u *RunSync) reschedule(plan schedule, isFailed bool) schedule {
	now := u.deps.Clock.Now()
	if !isFailed {
		plan.next, plan.failures = now.Add(u.deps.Interval()), 0
		return plan
	}
	plan.failures++
	wait := u.getBackoff(plan.failures)
	if retryAfter := u.round.retryAfter; retryAfter > 0 {
		wait, plan.retryAt = max(wait, retryAfter), now.Add(retryAfter)
	}
	plan.next = now.Add(wait)
	return plan
}

func getRetryAfter(err error) time.Duration {
	limited, _ := errors.AsType[sessiondomain.RateLimitedError](err)
	return min(limited.RetryAfter, longestRetryAfter)
}

func (u *RunSync) waitRetryAfter(ctx context.Context, retryAt time.Time) error {
	if wait := retryAt.Sub(u.deps.Clock.Now()); wait > 0 {
		return u.deps.Clock.Wait(ctx, wait)
	}
	return nil
}

func (u *RunSync) countRefusals(plan schedule, isWhole bool) schedule {
	switch {
	case u.round.isRefused && u.round.isSending:
		plan.refusals++
		plan.sendAt = u.deps.Clock.Now().Add(u.getBackoff(plan.refusals))
	case !u.round.isRefused && isWhole:
		plan.refusals, plan.sendAt = 0, time.Time{}
	}
	return plan
}

func (u *RunSync) getBackoff(failures int) time.Duration {
	interval := u.deps.Interval()
	limit, ceiling := interval, max(MaxBackoff, interval)
	for range failures {
		if limit >= ceiling {
			break
		}
		limit *= 2
	}
	limit = min(limit, ceiling)
	return limit - limit/2 + u.deps.Jitter.Pick(limit/2)
}

// wakeKind is what ended a wait of the loop.
type wakeKind int

const (
	wakeTimer wakeKind = iota + 1
	wakeChange
	wakeHint
)

func (u *RunSync) wait(ctx context.Context, next time.Time, isBackingOff bool) (domain.VaultID, wakeKind, error) {
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- u.deps.Clock.Wait(waitCtx, max(0, next.Sub(u.deps.Clock.Now()))) }()
	hints := u.deps.Hinted
	if isBackingOff {
		hints = nil
	}
	var id domain.VaultID
	kind := wakeChange
	select {
	case err := <-ended:
		return "", wakeTimer, err
	case id = <-u.deps.Changed:
	case id = <-hints:
		kind = wakeHint
	}
	cancel()
	if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
		return "", kind, err
	}
	return id, kind, ctx.Err()
}

func (u *RunSync) passAll(ctx context.Context) (bool, error) {
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return u.finish(ctx, &failure{vault: domain.Vault{}, err: err}, false)
	}
	var failed []failure
	isConnected := false
	for _, vault := range vaults {
		isPassed, err := u.pass(ctx, vault.ID)
		isConnected = isConnected || isPassed
		if err != nil {
			failed = append(failed, failure{vault: vault, err: err})
		}
	}
	isFailed, err := u.finish(ctx, u.pick(ctx, failed), isConnected)
	if err != nil || isFailed || u.round.isRefused {
		return isFailed, err
	}
	return false, u.deps.Health.Clear(ctx, subscriptiondomain.RefusedKey)
}

func (u *RunSync) passOne(ctx context.Context, id domain.VaultID) (bool, error) {
	isConnected, err := u.pass(ctx, id)
	if err == nil {
		return u.finish(ctx, nil, isConnected)
	}
	named := domain.Vault{ID: id, Name: "", Path: "", ManagedBy: ""}
	if vaults, listErr := u.deps.Host.GetVaults(ctx); listErr == nil {
		if at := slices.IndexFunc(vaults, func(vault domain.Vault) bool { return vault.ID == id }); at >= 0 {
			named = vaults[at]
		}
	}
	return u.finish(ctx, u.pick(ctx, []failure{{vault: named, err: err}}), isConnected)
}

func (u *RunSync) pick(ctx context.Context, failed []failure) *failure {
	var picked *failure
	for i := range failed {
		u.deps.Report(ctx, failed[i].vault.ID, failed[i].err)
		u.round.retryAfter = max(u.round.retryAfter, getRetryAfter(failed[i].err))
		if picked == nil || (isUnreachable(failed[i].err) && !isUnreachable(picked.err)) {
			picked = &failed[i]
		}
	}
	return picked
}

func isUnreachable(err error) bool {
	return errors.Is(err, sessiondomain.ErrUnreachable)
}

func (u *RunSync) pass(ctx context.Context, id domain.VaultID) (bool, error) {
	link, err := u.deps.State.ReadLink(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return false, nil
	}
	if err == nil && link.Kind == vaultlink.KindReceived {
		if err := u.deps.Pass.Execute(ctx, id); !errors.Is(err, share.ErrEnded) {
			return false, err
		}
		return false, nil
	}
	err = u.runPass(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return false, nil
	}
	if errors.Is(err, subscriptiondomain.ErrWritesRefused) {
		u.round.isRefused = true
		return true, nil
	}
	return true, err
}

func (u *RunSync) runPass(ctx context.Context, id domain.VaultID) error {
	if u.round.isSending {
		return u.deps.Pass.Execute(ctx, id)
	}
	return u.deps.Pass.Pull(ctx, id)
}

func (u *RunSync) finish(ctx context.Context, failed *failure, isConnected bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if failed == nil && isConnected {
		if err := u.deps.Warn.Execute(ctx); err != nil {
			u.deps.Report(ctx, "", err)
			failed = &failure{vault: domain.Vault{}, err: err}
		}
	}
	if failed == nil {
		return false, u.clear(ctx)
	}
	if isUnreachable(failed.err) {
		return true, u.raise(ctx, health.Item{Key: keyUnreachable, Text: "Could not reach the sync server", Detail: "", Action: nil, Severity: health.Warning})
	}
	if errors.As(failed.err, new(sessiondomain.RateLimitedError)) {
		u.round.limited = failed
		u.round.retryAfter = max(u.round.retryAfter, getRetryAfter(failed.err))
		return true, nil
	}
	return true, u.raiseFailed(ctx, failed.vault, failed.err)
}

func (u *RunSync) raiseFailed(ctx context.Context, vault domain.Vault, err error) error {
	text := textFailed
	if name := vault.Name; name != "" {
		text = "Could not sync the vault «" + truncate(name, maxName) + "»"
	}
	return u.raise(ctx, health.Item{Key: keyFailed, Text: text, Detail: truncate(u.deps.Describe(err), maxDetail), Action: nil, Severity: health.Warning})
}

func truncate(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

func (u *RunSync) raise(ctx context.Context, item health.Item) error {
	return u.deps.Health.Report(ctx, item)
}

func (u *RunSync) clear(ctx context.Context) error {
	for _, key := range []string{keyUnreachable, keyFailed} {
		if err := u.deps.Health.Clear(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

const (
	maxDetail  = 500
	maxName    = 60
	textFailed = "Could not sync a vault"
)

// failure is the error of the pass over one vault. A vault that is not known has an empty ID.
type failure struct {
	vault domain.Vault
	err   error
}
