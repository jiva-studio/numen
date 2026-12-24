package archive

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// GetRetention returns the confirmed device setting, including after a cleanup failure.
func (v *Vaults) GetRetention() retention.Policy {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	return v.retention.policy
}

// SetRetention restores the confirmed device setting before any vault opens.
func (v *Vaults) SetRetention(ctx context.Context, registry ports.VaultList, policy retention.Policy) error {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	v.mu.Lock()
	if len(v.stores) != 0 || v.retention.isLoaded {
		v.mu.Unlock()
		return conversation.ErrConflict
	}
	v.prepareExpiry(ctx)
	v.retention.policy = policy
	v.retention.isLoaded = true
	v.mu.Unlock()
	return refreshRetention(ctx, v, registry)
}

// RefreshRetention checks all registered vaults when the app returns to the foreground.
func (v *Vaults) RefreshRetention(ctx context.Context, registry ports.VaultList) error {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	return refreshRetention(ctx, v, registry)
}

func refreshRetention(ctx context.Context, v *Vaults, registry ports.VaultList) error {
	if v.retention.policy == (retention.Policy{}) {
		return nil
	}
	ids, err := getVaultIDs(ctx, registry)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := CheckExpiry(ctx, getArchive(ctx, v, id, true)); err != nil {
			return err
		}
	}
	return nil
}

func (v *Vaults) prepareExpiry(ctx context.Context) {
	if v.startExpiry != nil {
		return
	}
	lifetime, cancel := context.WithCancel(ctx)
	v.cancel = cancel
	v.startExpiry = func(a *Archive) {
		go runExpiry(lifetime, a)
	}
}

func runExpiry(ctx context.Context, a *Archive) {
	for ctx.Err() == nil {
		a.mu.Lock()
		changed := a.changed
		isFinite := a.policy != (retention.Policy{})
		a.mu.Unlock()
		var tick <-chan time.Time
		if isFinite {
			call, cancel := context.WithTimeout(ctx, time.Minute)
			err := CheckExpiry(call, a)
			cancel()
			if err != nil {
				changed = nil
			}
			tick = a.clock.StartTimer(time.Minute)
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
