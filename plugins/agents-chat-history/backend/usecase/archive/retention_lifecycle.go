package archive

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

func (r *deviceRetention) getPolicy() retention.Policy {
	if r.policy == nil {
		return retention.Policy{}
	}
	return *r.policy
}

// GetRetention returns the confirmed device setting, including after a cleanup failure.
func GetRetention(v *Vaults) retention.Policy {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	return v.retention.getPolicy()
}

// SetRetention restores the confirmed device setting before any vault opens.
func SetRetention(ctx context.Context, v *Vaults, registry ports.VaultList, policy retention.Policy) error {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	v.mu.Lock()
	if len(v.stores) != 0 || v.retention.policy != nil {
		v.mu.Unlock()
		return conversation.ErrConflict
	}
	if v.stop == nil {
		v.stop = context.AfterFunc(ctx, func() { stopPublications(v) })
	}
	v.retention.policy = &policy
	v.mu.Unlock()
	return refreshRetention(ctx, v, registry)
}

// RefreshRetention checks all registered vaults when the app returns to the foreground.
func RefreshRetention(ctx context.Context, v *Vaults, registry ports.VaultList) error {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	return refreshRetention(ctx, v, registry)
}

func refreshRetention(ctx context.Context, v *Vaults, registry ports.VaultList) error {
	if v.retention.getPolicy() == (retention.Policy{}) {
		return nil
	}
	ids, err := getVaultIDs(ctx, registry, false)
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
