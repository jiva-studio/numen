// Package syncvault runs a pass over a synced vault, pulling what changed on the server and then pushing what
// changed on this device, and loops over the connected vaults.
package syncvault

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// ErrNotConnected means the vault has no synced vault to sync with.
var ErrNotConnected = vaultlink.ErrNotConnected

// ReceivedSyncer runs a pass over a vault that receives a share.
type ReceivedSyncer interface {
	Execute(ctx context.Context, id domain.VaultID) error
}

// Opener readies a synced vault of this device for a pass, and reports whether the pass goes on.
type Opener interface {
	Execute(ctx context.Context, id domain.VaultID, link vaultlink.Link) (ports.OpenedVault, bool, error)
}

// Preparer readies a pass before anything is sent: it pulls, recovers after a restored server, and reports whether
// the pass goes on.
type Preparer interface {
	Execute(ctx context.Context, in ports.PullInput) (restore.PullResult, bool, error)
}

// ShareKeys keeps the keys of the shares current: Wrap wraps the keys of new shares, Rotate rotates the due ones.
type ShareKeys interface {
	Wrap(ctx context.Context, id domain.VaultID, shares []share.Root) error
	Rotate(ctx context.Context, id domain.VaultID, shares []share.Root) ([]share.Root, error)
}

// VaultKey gives a vault the key of the epoch of the account keys in the chain when that is due, and reports whether the
// newest key of the vault changed and whether it is still of an earlier epoch.
type VaultKey interface {
	RotateVault(ctx context.Context, id domain.VaultID) (ports.VaultKeyState, error)
}

// Pusher sends the changes of a vault and returns what the pushes learned, or reports whether it has changes to send.
type Pusher interface {
	Execute(ctx context.Context, in ports.PushInput) (ports.PushResult, error)
	HasUnsent(ctx context.Context, in ports.PushInput) (ports.PushResult, bool, error)
}

// Puller brings the changes of the server into the vault.
type Puller interface {
	Execute(ctx context.Context, in ports.PullInput) (restore.PullResult, error)
}

// Reporter keeps the warnings of a pass. PutFileList tells the host that the server can have files of the vault that are
// not on this device, so the host keeps the texts of the files that are gone until a list is complete. ReportFileList
// tells the host that at the time it knew every file of the vault, unless one is missing.
type Reporter interface {
	Settle(ctx context.Context, id domain.VaultID, err error) error
	Report(ctx context.Context, id domain.VaultID, found ports.PassFindings) error
	ClearRefused(ctx context.Context) error
	PutFileList(ctx context.Context, id domain.VaultID) error
	ReportFileList(ctx context.Context, id domain.VaultID, at time.Time) error
}

// Deps are what a pass needs: the lock and the link of the vault, its steps, and where it keeps how it ended.
type Deps struct {
	Locker   ports.VaultLocker
	Links    ports.Links
	Steps    Steps
	Progress ports.Statuses
	Clock    ports.Clock
}

// Steps are the use cases a pass runs. Received alone runs the pass over a vault that receives a share; the others run
// in the order Open, Prepare, Keys, VaultKey, Push, Pull, and Reports warns of what they found and tells the
// host of the vault before the first step and of the files after a pass that pulled and sent everything.
type Steps struct {
	Received ReceivedSyncer
	Open     Opener
	Prepare  Preparer
	Keys     ShareKeys
	VaultKey VaultKey
	Push     Pusher
	Pull     Puller
	Reports  Reporter
}

// SyncVault runs one pass over one vault.
type SyncVault struct {
	deps Deps
}

// NewSyncVault returns the use case over the dependencies.
func NewSyncVault(deps Deps) *SyncVault {
	return &SyncVault{deps: deps}
}

// pass is one pass over one vault: the authors whose revisions it trusts, the shares of the vault, what the pulls
// found, the pushes once they start, and whether it held the changes for a pending vault key. startedAt is before its first
// pull, and isComplete is whether the last one read every change of the server.
type pass struct {
	id               domain.VaultID
	authors          trust.Authors
	shares           []share.Root
	conflicts        []string
	resolved         int
	unverified       int
	sent             *ports.PushResult
	isSettlingListed bool
	isKeyPending     bool
	startedAt        time.Time
	isComplete       bool
}

func (p *pass) getPullInput() ports.PullInput {
	return ports.PullInput{VaultID: p.id, IsAuthor: p.authors.IsTrusted, Shares: p.shares}
}

func (p *pass) getPushInput() ports.PushInput {
	return ports.PushInput{VaultID: p.id, Shares: p.shares, Conflicts: p.conflicts, IsSettlingListed: p.isSettlingListed, IsUnreadableRefused: false}
}

func (p *pass) addPulled(result restore.PullResult) {
	p.conflicts = result.Conflicts
	p.resolved += len(result.Resolved)
	p.unverified = result.Unverified
	p.isComplete = result.IsComplete
}

// Execute pulls, then pushes, and keeps the warnings of the vault. It returns ErrNotConnected for a vault that is
// not connected, and subscription.ErrWritesRefused when the server refused the changes; such a pass keeps the time of
// the last pass whose changes were sent. A pass whose vault waits for the key of the epoch of the chain sends nothing,
// says so in its status and returns nil.
func (u *SyncVault) Execute(ctx context.Context, id domain.VaultID) error {
	return u.execute(ctx, id, true, false)
}

// Flush is Execute that also sends the notes written less than ten seconds ago and the removals waiting out their delay:
// the last pass before the sync stops, which leaves nothing for a later pass.
func (u *SyncVault) Flush(ctx context.Context, id domain.VaultID) error {
	return u.execute(ctx, id, true, true)
}

// Pull pulls and keeps the warnings of the vault, and sends nothing. It returns subscription.ErrWritesRefused when changes
// are left to send.
func (u *SyncVault) Pull(ctx context.Context, id domain.VaultID) error {
	return u.execute(ctx, id, false, false)
}

// Unsent finds the changes of a vault that did not reach the server with the push step of a pass.
type Unsent struct{ push Pusher }

// NewUnsent returns the check of unsent changes that uses the push step of pass.
func NewUnsent(pass *SyncVault) *Unsent { return &Unsent{push: pass.deps.Steps.Push} }

// HasUnsent reports whether the vault has changes that did not reach the server: a file or a removal still to send, a
// file the storage rejected, or a declared file that cannot be looked at. It reads the vault only and sends nothing; the caller holds the lock of the vault.
func (u *Unsent) HasUnsent(ctx context.Context, id domain.VaultID) (bool, error) {
	input := ports.PushInput{VaultID: id, Shares: nil, Conflicts: nil, IsSettlingListed: true, IsUnreadableRefused: true}
	left, isUnsent, err := u.push.HasUnsent(ctx, input)
	if err != nil {
		return false, err
	}
	return isUnsent || len(left.Failures) > 0, nil
}

func (u *SyncVault) execute(ctx context.Context, id domain.VaultID, isSending, isSettlingListed bool) error {
	passCtx, unlock, err := u.deps.Locker.LockPass(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	err = u.executeLocked(passCtx, id, isSending, isSettlingListed)
	if err != nil && ctx.Err() == nil && errors.Is(context.Cause(passCtx), ports.ErrPassCanceled) {
		return ports.ErrPassCanceled
	}
	return err
}

func (u *SyncVault) executeLocked(ctx context.Context, id domain.VaultID, isSending, isSettlingListed bool) error {
	link, err := u.deps.Links.ReadLink(ctx, id)
	if err != nil {
		return err
	}
	if err := u.deps.Steps.Reports.PutFileList(ctx, id); err != nil {
		return err
	}
	if link.Kind == vaultlink.KindReceived {
		return u.deps.Steps.Received.Execute(ctx, id)
	}
	opened, isOpen, err := u.deps.Steps.Open.Execute(ctx, id, link)
	if err != nil || !isOpen {
		return err
	}
	p := &pass{
		id: id, authors: opened.Authors, shares: opened.Shares, conflicts: nil, resolved: 0, unverified: 0, sent: nil, isSettlingListed: isSettlingListed,
		isKeyPending: false, startedAt: u.deps.Clock.Now(), isComplete: false,
	}
	if !isSending {
		return u.pullOnly(ctx, p)
	}
	if err := u.deps.Steps.Keys.Wrap(ctx, id, p.shares); err != nil {
		return err
	}
	return u.run(ctx, p)
}

func (u *SyncVault) run(ctx context.Context, p *pass) error {
	if isReady, err := u.prepare(ctx, p); err != nil || !isReady {
		return err
	}
	shares, err := u.deps.Steps.Keys.Rotate(ctx, p.id, p.shares)
	if err != nil {
		return u.settle(ctx, p, err)
	}
	p.shares = shares
	key, err := u.deps.Steps.VaultKey.RotateVault(ctx, p.id)
	if err != nil {
		return u.settle(ctx, p, err)
	}
	if key.IsPending {
		p.isKeyPending = true
		return u.writeEarlierStatus(ctx, p)
	}
	sent, err := sendChanges(ctx, u.deps.Steps.Push, u.deps.Steps.VaultKey, p)
	if keepErr := keepSent(ctx, u.deps.Steps.Reports, p, sent); keepErr != nil {
		return keepErr
	}
	if p.isKeyPending {
		return u.writeEarlierStatus(ctx, p)
	}
	if err != nil {
		return u.settle(ctx, p, err)
	}
	return finishSent(ctx, u, p, sent)
}

func finishSent(ctx context.Context, u *SyncVault, p *pass, sent ports.PushResult) error {
	if sent.IsRetry || sent.IsSent {
		if err := u.pull(ctx, p); err != nil {
			return err
		}
	}
	if err := u.writeStatus(ctx, p, u.deps.Clock.Now(), true); err != nil {
		return err
	}
	if sent.InternalErr != nil {
		// The warnings of the report go first: it clears the one a refused file raises.
		return u.settle(ctx, p, sent.InternalErr)
	}
	return reportFileList(ctx, u.deps.Steps.Reports, p)
}

func reportFileList(ctx context.Context, reports Reporter, p *pass) error {
	if !p.isComplete {
		return nil
	}
	return reports.ReportFileList(ctx, p.id, p.startedAt)
}

func sendChanges(ctx context.Context, pusher Pusher, vaultKey VaultKey, p *pass) (ports.PushResult, error) {
	sent, err := pusher.Execute(ctx, p.getPushInput())
	if !errors.Is(err, transfer.ErrInvalidRevision) {
		return sent, err
	}
	key, keyErr := vaultKey.RotateVault(ports.WithFreshReads(ctx), p.id)
	switch {
	case keyErr != nil:
		return sent, errors.Join(err, keyErr)
	case key.IsPending:
		p.isKeyPending = true
		return sent, nil
	case !key.IsChanged:
		return sent, err
	}
	p.shares = sent.Shares
	again, err := pusher.Execute(ctx, p.getPushInput())
	again.IsSent, again.IsAccepted, again.IsRetry = again.IsSent || sent.IsSent, again.IsAccepted || sent.IsAccepted, again.IsRetry || sent.IsRetry
	return again, err
}

func keepSent(ctx context.Context, reports Reporter, p *pass, sent ports.PushResult) error {
	p.sent, p.shares = &sent, sent.Shares
	if !sent.IsAccepted {
		return nil
	}
	return reports.ClearRefused(ctx)
}

func (u *SyncVault) pullOnly(ctx context.Context, p *pass) error {
	if isReady, err := u.prepare(ctx, p); err != nil || !isReady {
		return err
	}
	sent, isUnsent, err := u.deps.Steps.Push.HasUnsent(ctx, p.getPushInput())
	if err != nil {
		return err
	}
	p.sent = &sent
	if isUnsent {
		if err := u.writeEarlierStatus(ctx, p); err != nil {
			return err
		}
		return subscriptiondomain.ErrWritesRefused
	}
	if err := u.writeStatus(ctx, p, u.deps.Clock.Now(), true); err != nil {
		return err
	}
	return reportFileList(ctx, u.deps.Steps.Reports, p)
}

func (u *SyncVault) prepare(ctx context.Context, p *pass) (bool, error) {
	pulled, isReady, err := u.deps.Steps.Prepare.Execute(ctx, p.getPullInput())
	if err != nil || !isReady {
		return false, err
	}
	p.addPulled(pulled)
	return true, nil
}

func (u *SyncVault) pull(ctx context.Context, p *pass) error {
	result, err := u.deps.Steps.Pull.Execute(ctx, p.getPullInput())
	if err != nil {
		return err
	}
	p.addPulled(result)
	return nil
}

func (u *SyncVault) settle(ctx context.Context, p *pass, err error) error {
	err = u.deps.Steps.Reports.Settle(ctx, p.id, err)
	if !errors.Is(err, subscriptiondomain.ErrWritesRefused) {
		return err
	}
	if err := u.writeEarlierStatus(ctx, p); err != nil {
		return err
	}
	return subscriptiondomain.ErrWritesRefused
}

func (u *SyncVault) writeEarlierStatus(ctx context.Context, p *pass) error {
	status, err := u.deps.Progress.ReadStatus(ctx, p.id)
	if err != nil {
		return err
	}
	return u.writeStatus(ctx, p, status.LastSyncedAt, false)
}

func (u *SyncVault) writeStatus(ctx context.Context, p *pass, syncedAt time.Time, isSent bool) error {
	conflicts := len(p.conflicts) + p.resolved
	found := ports.PassFindings{Conflicts: conflicts, Unverified: p.unverified, Clashes: 0, IsClashKnown: isSent, Failures: nil}
	if p.sent != nil {
		found.Clashes, found.Failures = p.sent.Clashes, p.sent.Failures
	}
	if err := u.deps.Steps.Reports.Report(ctx, p.id, found); err != nil {
		return err
	}
	return u.deps.Progress.WriteStatus(ctx, p.id, ports.Status{LastSyncedAt: syncedAt, ConflictCount: conflicts, IsKeyPending: p.isKeyPending})
}
