// Package prepare readies a pass over a synced vault before anything is sent: it sweeps the staged files, waits
// for the answer to paused removals, pulls the changes of the server, and recovers the vault after the server was
// restored or deleted it, with the account read from the server rather than from the answers kept for the passes.
package prepare

import (
	"bytes"
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	keyWentBack       = "restore-went-back"
	keyEpochUntrusted = "restore-epoch-untrusted"
	keyDiverged       = "restore-diverged"

	textWentBack       = "The sync server went back to an earlier state"
	textEpochUntrusted = "The restore announcement of the sync server is not signed by a known root key and was ignored"
	textDiverged       = "The sync server holds another history than this computer"
	textEpochMismatch  = "The sync server reported a restore that its signed announcement does not confirm, so nothing was changed"
)

// Sweeper deletes the staged files of the vault that no download names.
type Sweeper interface {
	Sweep(ctx context.Context, vault domain.VaultID) error
}

// Puller brings the changes of the server into the vault.
type Puller interface {
	Execute(ctx context.Context, in ports.PullInput) (restore.PullResult, error)
}

// AccountRecoverer recovers the logs of the account after the server was restored.
type AccountRecoverer interface {
	Execute(ctx context.Context) error
}

// VaultKeys leaves a vault the keys the catalog of the server holds, one of each epoch, and reports whether a key of
// this device changed.
type VaultKeys interface {
	Execute(ctx context.Context, id domain.VaultID) (bool, error)
}

// VaultRecoverer recovers the notes of one vault after the server was restored.
type VaultRecoverer interface {
	Execute(ctx context.Context, id domain.VaultID) error
}

// Registrar registers a vault as a new synced vault with a fresh key.
type Registrar interface {
	Execute(ctx context.Context, id domain.VaultID) error
}

// Settler turns an error of the server that the person can act on into its warning.
type Settler interface {
	Settle(ctx context.Context, id domain.VaultID, err error) error
}

// UnrestoredReporter warns of the files of the vault the recovery could not bring back.
type UnrestoredReporter interface {
	Execute(ctx context.Context, id domain.VaultID) error
}

// Deps are what readying a pass needs.
type Deps struct {
	Sweep          Sweeper
	Pauses         ports.Pauses
	Pull           Puller
	Epochs         ports.Epochs
	RecoverAccount AccountRecoverer
	Keys           VaultKeys
	RecoverVault   VaultRecoverer
	Forget         ports.Forgetter
	Register       Registrar
	Settle         Settler
	Health         ports.Health
	Unrestored     UnrestoredReporter
}

// Prepare readies a pass over a synced vault.
type Prepare struct {
	deps Deps
}

// NewPrepare returns the use case over the dependencies.
func NewPrepare(deps Deps) *Prepare {
	return &Prepare{deps: deps}
}

// attempt is the pulls of one preparation: what they pull, the last result, and the files every pull resolved.
type attempt struct {
	in       ports.PullInput
	pulled   restore.PullResult
	resolved []string
}

// Execute readies the pass over the vault of in and reports whether it goes on. The result is that of the last pull,
// with the files every pull resolved. A pass whose removals wait for an answer, or whose server went back or holds
// another history, does not go on.
func (u *Prepare) Execute(ctx context.Context, in ports.PullInput) (restore.PullResult, bool, error) {
	a := &attempt{in: in, pulled: restore.PullResult{Verdict: 0, EpochID: nil, Applied: nil, Conflicts: nil, Unverified: 0, Resolved: nil, Unsaved: nil}, resolved: nil}
	if err := u.deps.Sweep.Sweep(ctx, in.VaultID); err != nil {
		return a.pulled, false, err
	}
	if isPaused, err := u.deps.Pauses.HasPending(ctx, in.VaultID); isPaused || err != nil {
		return a.pulled, false, err
	}
	isReady, err := u.pullOrRecover(ctx, a)
	if err != nil || !isReady {
		return a.pulled, false, err
	}
	a.pulled.Resolved = a.resolved
	return a.pulled, true, u.deps.Unrestored.Execute(ctx, in.VaultID)
}

func (u *Prepare) pull(ctx context.Context, a *attempt) error {
	result, err := u.deps.Pull.Execute(ctx, a.in)
	if err != nil {
		return err
	}
	a.pulled = result
	a.resolved = append(a.resolved, result.Resolved...)
	return nil
}

func (u *Prepare) pullOrRecover(ctx context.Context, a *attempt) (bool, error) {
	err := u.pull(ctx, a)
	switch {
	case errors.Is(err, vaultlink.ErrNoVault):
		return u.recover(ctx, a)
	case err != nil:
		return false, err
	case a.pulled.Verdict == restore.WentBack:
		return false, u.raise(ctx, keyWentBack, a.in.VaultID, textWentBack)
	case a.pulled.Verdict == restore.Changed:
		return u.recoverIfAnnounced(ctx, a)
	}
	if err := u.clearRestore(ctx, a.in.VaultID); err != nil {
		return false, err
	}
	return true, u.pullWithFreshKeys(ctx, a)
}

// pullWithFreshKeys reads the keys of the vault from the server again after a pull that held revisions it could not
// open, and pulls again when a key of this device changed.
func (u *Prepare) pullWithFreshKeys(ctx context.Context, a *attempt) error {
	if a.pulled.Unverified == 0 {
		return nil
	}
	isChanged, err := u.deps.Keys.Execute(ports.WithFreshReads(ctx), a.in.VaultID)
	if err != nil || !isChanged {
		return err
	}
	return u.pull(ctx, a)
}

func (u *Prepare) recoverIfAnnounced(ctx context.Context, a *attempt) (bool, error) {
	id, err := u.deps.Epochs.GetRestoreID(ctx)
	if err != nil || (id != nil && bytes.Equal(id, a.pulled.EpochID)) {
		return u.recover(ctx, a)
	}
	return false, u.raise(ctx, keyEpochUntrusted, a.in.VaultID, textEpochMismatch)
}

func (u *Prepare) recover(ctx context.Context, a *attempt) (bool, error) {
	ctx, id := ports.WithFreshReads(ctx), a.in.VaultID
	err := u.deps.RecoverAccount.Execute(ctx)
	if err == nil {
		_, err = u.deps.Keys.Execute(ctx, id)
	}
	if err == nil {
		err = u.deps.RecoverVault.Execute(ctx, id)
	}
	if errors.Is(err, restore.ErrForeignJournal) {
		return u.registerAgain(ctx, a)
	}
	switch {
	case errors.Is(err, restore.ErrEpochUntrusted):
		return false, u.raise(ctx, keyEpochUntrusted, id, textEpochUntrusted)
	case errors.Is(err, restore.ErrDiverged):
		return false, u.raise(ctx, keyDiverged, id, textDiverged)
	case err != nil:
		return false, u.deps.Settle.Settle(ctx, id, err)
	}
	if err := u.clearRestore(ctx, id); err != nil {
		return false, err
	}
	if err := u.pull(ctx, a); err != nil {
		return false, err
	}
	return a.pulled.Verdict == restore.Same, nil
}

func (u *Prepare) registerAgain(ctx context.Context, a *attempt) (bool, error) {
	id := a.in.VaultID
	if err := u.deps.Forget.ForgetVault(ctx, id); err != nil {
		return false, err
	}
	if err := u.deps.Register.Execute(ctx, id); err != nil {
		return false, u.deps.Settle.Settle(ctx, id, err)
	}
	if err := u.pull(ctx, a); err != nil {
		return false, err
	}
	return a.pulled.Verdict == restore.Same, nil
}

func (u *Prepare) raise(ctx context.Context, key string, id domain.VaultID, text string) error {
	return u.deps.Health.Report(ctx, health.Item{Key: healthkey.Create(key, string(id)), Severity: health.Error, Text: text, Detail: "", Action: nil})
}

func (u *Prepare) clearRestore(ctx context.Context, id domain.VaultID) error {
	for _, key := range []string{keyWentBack, keyEpochUntrusted, keyDiverged} {
		if err := u.deps.Health.Clear(ctx, healthkey.Create(key, string(id))); err != nil {
			return err
		}
	}
	return nil
}
