// Package join adds this device to the devices of the identity it restored from the recovery words, by reading the chain of
// the root of that identity from the account server for the host. The host restored the identity on its own already; the join
// only appends this device to a chain the server holds, or confirms that the server holds none.
package join

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

const (
	watchInterval = 15 * time.Second
	refusedKey    = "restore-join-refused"
	refusedText   = "health.joinRefused"
)

// Identity is the restored identity the host keeps until the plugin joins it.
type Identity interface {
	GetPendingRestore(ctx context.Context) (session.PendingRestore, error)
	SignAsRecovery(ctx context.Context, message []byte) ([]byte, error)
	CompleteRestore(ctx context.Context, chain []byte) error
	GetPublicIdentity(ctx context.Context) (session.Identity, error)
	// PutAccountDeleted tells the host that the server deleted the account, so it accepts that no chain is left.
	PutAccountDeleted(ctx context.Context, account string) error
}

// Server is the account server, which gives the chain of an account to the holder of its recovery key.
type Server interface {
	GetChainReadChallenge(ctx context.Context, rootSignKey []byte) (session.Challenge, error)
	GetAccountChainByRoot(ctx context.Context, challengeID, rootSignKey, signature []byte) (session.AccountChain, error)
}

// Chooser records that the person chose on this device to use the account server.
type Chooser interface {
	Execute(ctx context.Context) error
}

// Deps are what Join needs. Choose, Wake and Health are optional: Wake ends the wait of the chain loop, which signs in with the
// joined identity, and Health shows the person a join the host refused. Choose wakes nothing by itself: the identity is not joined yet
// when it runs.
type Deps struct {
	Identity Identity
	Server   Server
	Choose   Chooser
	Wake     func()
	Health   ports.Health
}

// Join joins a restored identity to the chain of its root.
type Join struct{ deps Deps }

// NewJoin returns the use case over the dependencies.
func NewJoin(deps Deps) *Join { return &Join{deps: deps} }

// Execute gives the host the chain the server holds for the root of the restored identity, or none when the server holds no such
// account, and reports whether there was a join to do. A join wakes the chain loop. An account the server holds chooses the
// account server on this device before the host completes the restore, which erases it: a choice that cannot be recorded keeps the
// restore pending, and the next join records it. The host receives the deletion of an account first and then accepts that no
// chain is left. A chain the host refuses, older than the chain mark of the recovery kit or of another
// history, is shown to the person as a warning until a join succeeds; the restored identity keeps working on this device either way.
func (u *Join) Execute(ctx context.Context) (bool, error) {
	pending, err := u.deps.Identity.GetPendingRestore(ctx)
	if err != nil || !pending.IsPending {
		return false, err
	}
	challenge, err := u.deps.Server.GetChainReadChallenge(ctx, pending.RootSignKey)
	if err != nil {
		return false, err
	}
	signature, err := u.deps.Identity.SignAsRecovery(ctx, challenge.Message)
	if err != nil {
		return false, ignoreNoRestore(err)
	}
	account, err := u.deps.Server.GetAccountChainByRoot(ctx, challenge.ID, pending.RootSignKey, signature)
	if err != nil {
		return false, err
	}
	if err := u.prepare(ctx, pending, account); err != nil {
		return false, err
	}
	var chain []byte
	if account.IsFound {
		chain = account.Chain
	}
	if err := u.deps.Identity.CompleteRestore(ctx, chain); err != nil {
		return false, errors.Join(ignoreNoRestore(err), u.reportRefused(ctx, err))
	}
	if u.deps.Wake != nil {
		defer u.deps.Wake()
	}
	return true, u.clearRefused(ctx)
}

func (u *Join) prepare(ctx context.Context, pending session.PendingRestore, account session.AccountChain) error {
	if account.IsFound {
		if u.deps.Choose == nil {
			return nil
		}
		return u.deps.Choose.Execute(ctx)
	}
	if !account.IsDeleted {
		return nil
	}
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	// The person may have replaced the identity while the server answered.
	if !bytes.Equal(public.DeviceSignKey, pending.DeviceSignKey) {
		return nil
	}
	return u.deps.Identity.PutAccountDeleted(ctx, public.AccountFingerprint)
}

func (u *Join) reportRefused(ctx context.Context, err error) error {
	if u.deps.Health == nil || !errors.Is(err, session.ErrInvalidChain) {
		return nil
	}
	return u.deps.Health.Report(ctx, health.Item{Key: refusedKey, Severity: health.Warning, Text: refusedText})
}

func (u *Join) clearRefused(ctx context.Context) error {
	if u.deps.Health == nil {
		return nil
	}
	return u.deps.Health.Clear(ctx, refusedKey)
}

func ignoreNoRestore(err error) error {
	if errors.Is(err, session.ErrNoPendingRestore) {
		return nil
	}
	return err
}

// Watch joins a restored identity as soon as one waits.
type Watch struct {
	join  *Join
	clock ports.Clock
}

// NewWatch returns the use case over a join and a clock.
func NewWatch(join *Join, clock ports.Clock) *Watch { return &Watch{join: join, clock: clock} }

// Execute looks for a restored identity to join every fifteen seconds until ctx ends, and returns its error. A join that cannot be
// done now is tried again. A join whose chain the host refused is not tried again until the work starts over, after a restart of the
// plugin or a change of the server: the server would give the same chain.
func (u *Watch) Execute(ctx context.Context) error {
	for {
		_, err := u.join.Execute(ctx)
		if err != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, session.ErrInvalidChain) {
			<-ctx.Done()
			return ctx.Err()
		}
		if err := u.clock.Wait(ctx, watchInterval); err != nil {
			return err
		}
	}
}
