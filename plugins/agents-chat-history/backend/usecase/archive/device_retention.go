package archive

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// DevicePreview holds the revisions and affected chats of every vault on the device.
type DevicePreview struct {
	policy retention.Policy
	plans  []RetentionPlan
}

func (p DevicePreview) GetCount() int {
	count := 0
	for _, plan := range p.plans {
		count += plan.GetCount()
	}
	return count
}

// GetDevicePreview checks closed vaults through the same bound store as the shown vault.
func (v *Vaults) GetDevicePreview(ctx context.Context, registry ports.VaultList, policy retention.Policy) (DevicePreview, error) {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	ids, err := getVaultIDs(ctx, registry)
	if err != nil {
		return DevicePreview{}, err
	}
	preview := DevicePreview{policy: policy, plans: make([]RetentionPlan, 0, len(ids))}
	for _, id := range ids {
		plan, err := GetRetentionPreview(ctx, getArchive(ctx, v, id, false), policy)
		if err != nil {
			return DevicePreview{}, err
		}
		preview.plans = append(preview.plans, plan)
	}
	return preview, nil
}

func getVaultIDs(ctx context.Context, registry ports.VaultList) ([]string, error) {
	if registry == nil {
		return nil, conversation.ErrInvalid
	}
	entries, err := registry.GetVaultList(ctx)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, conversation.ErrMissing
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.ID == "" || entry.IsMissing {
			return nil, conversation.ErrMissing
		}
		ids = append(ids, string(entry.ID))
	}
	slices.Sort(ids)
	if len(slices.Compact(ids)) != len(entries) {
		return nil, conversation.ErrConflict
	}
	return ids, nil
}

// CheckDevicePreview rejects confirmations after a membership, revision or deadline change.
func (v *Vaults) CheckDevicePreview(ctx context.Context, registry ports.VaultList, confirmed DevicePreview) error {
	latest, err := v.GetDevicePreview(ctx, registry, confirmed.policy)
	if err != nil {
		return err
	}
	if !slices.EqualFunc(confirmed.plans, latest.plans, arePlansEqual) {
		return conversation.ErrConflict
	}
	return ctx.Err()
}

func arePlansEqual(left, right RetentionPlan) bool {
	return left.vaultID == right.vaultID && left.current == right.current && left.proposed == right.proposed &&
		left.revision == right.revision && slices.Equal(left.expired, right.expired)
}

// ApplyDevice commits a confirmed policy only after rechecking every vault under its write guard.
func (v *Vaults) ApplyDevice(ctx context.Context, registry ports.VaultList, confirmed DevicePreview,
	persist func(context.Context, retention.Policy) error) error {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	if persist == nil {
		return conversation.ErrInvalid
	}
	ids, err := getVaultIDs(ctx, registry)
	if err != nil {
		return err
	}
	if len(ids) != len(confirmed.plans) || len(v.stores) != len(ids) {
		return conversation.ErrConflict
	}
	committed, err := confirmDevice(ctx, v, registry, ids, confirmed, persist)
	if committed {
		for _, id := range ids {
			getArchive(ctx, v, id, true)
		}
	}
	return err
}

func confirmDevice(ctx context.Context, v *Vaults, registry ports.VaultList, ids []string, confirmed DevicePreview,
	persist func(context.Context, retention.Policy) error) (bool, error) {
	archives := make([]*Archive, len(ids))
	for i, id := range ids {
		if id != confirmed.plans[i].vaultID || v.stores[id] == nil {
			return false, conversation.ErrConflict
		}
		archives[i] = v.stores[id]
		archives[i].mu.Lock()
		defer archives[i].mu.Unlock()
	}
	if err := checkPlans(ctx, archives, confirmed); err != nil {
		return false, err
	}
	current, err := getVaultIDs(ctx, registry)
	if err != nil {
		return false, err
	}
	if !slices.Equal(current, ids) {
		return false, conversation.ErrConflict
	}
	if err := persist(ctx, confirmed.policy); err != nil {
		return false, err
	}
	v.retention.policy = confirmed.policy
	v.retention.isLoaded = true
	for _, a := range archives {
		a.policy = confirmed.policy
		a.notify()
	}
	return true, applyExpiry(ctx, archives)
}

func checkPlans(ctx context.Context, archives []*Archive, confirmed DevicePreview) error {
	for i, a := range archives {
		plan, err := readRetentionPreview(ctx, a, confirmed.policy)
		if err != nil {
			return err
		}
		if !arePlansEqual(plan, confirmed.plans[i]) {
			return conversation.ErrConflict
		}
	}
	return ctx.Err()
}

func applyExpiry(ctx context.Context, archives []*Archive) error {
	for _, a := range archives {
		if _, err := a.readCatalog(ctx); err != nil {
			return err
		}
	}
	return nil
}
