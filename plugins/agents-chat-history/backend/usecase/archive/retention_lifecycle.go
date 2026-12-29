package archive

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// RefreshRetention checks the expiry of the chats of every vault on the device, each by its own policy. A vault that fails
// does not stop the others.
func RefreshRetention(ctx context.Context, v *Vaults, registry ports.VaultList) error {
	entries, err := registry.GetVaultList(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, entry := range entries {
		if !entry.IsMissing {
			failures = append(failures, refreshVault(ctx, v, string(entry.ID)))
		}
	}
	return errors.Join(failures...)
}

func refreshVault(ctx context.Context, v *Vaults, id string) error {
	policy, err := readPolicy(ctx, getArchive(ctx, v, id, false).records)
	if err != nil || policy == (retention.Policy{}) {
		return err
	}
	return CheckExpiry(ctx, v.GetArchive(ctx, id))
}

func runExpiry(ctx context.Context, a *Archive) {
	for ctx.Err() == nil {
		select {
		case <-a.done:
			return
		default:
		}
		a.mu.Lock()
		changed := a.changed
		a.mu.Unlock()
		call, cancel := context.WithTimeout(ctx, time.Minute)
		hasPeriod, err := checkExpiry(call, a)
		cancel()
		var tick <-chan time.Time
		if hasPeriod || err != nil {
			tick = a.clock.StartTimer(time.Minute)
		}
		if err != nil {
			changed = nil
		}
		select {
		case <-ctx.Done():
			return
		case <-a.done:
			return
		case <-changed:
		case <-tick:
		}
	}
}
