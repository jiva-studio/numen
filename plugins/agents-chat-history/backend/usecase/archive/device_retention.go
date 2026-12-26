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
func GetDevicePreview(ctx context.Context, v *Vaults, registry ports.VaultList, policy retention.Policy) (DevicePreview, error) {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	ids, err := getVaultIDs(ctx, registry, v.retention.canSkipMissing(policy))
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

// canSkipMissing reports whether applying a policy can do without the unavailable vaults:
// it removes no chat that the current one keeps.
func (r *deviceRetention) canSkipMissing(proposed retention.Policy) bool {
	return !proposed.IsShorterThan(r.getPolicy())
}

func getVaultIDs(ctx context.Context, registry ports.VaultList, canSkipMissing bool) ([]string, error) {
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
		if entry.ID == "" || entry.IsMissing && !canSkipMissing {
			return nil, conversation.ErrMissing
		}
		if !entry.IsMissing {
			ids = append(ids, string(entry.ID))
		}
	}
	slices.Sort(ids)
	if len(slices.Compact(slices.Clone(ids))) != len(ids) {
		return nil, conversation.ErrConflict
	}
	return ids, nil
}

func arePlansEqual(left, right RetentionPlan) bool {
	return left.vaultID == right.vaultID && left.current == right.current && left.proposed == right.proposed &&
		left.revision == right.revision && slices.Equal(left.expired, right.expired)
}

// ApplyDevice commits a confirmed policy only after rechecking every vault under its write guard.
func ApplyDevice(ctx context.Context, v *Vaults, registry ports.VaultList, confirmed DevicePreview,
	persist func(context.Context, retention.Policy) error) error {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	if persist == nil {
		return conversation.ErrInvalid
	}
	canSkipMissing := v.retention.canSkipMissing(confirmed.policy)
	ids, err := getVaultIDs(ctx, registry, canSkipMissing)
	if err != nil {
		return err
	}
	if len(ids) != len(confirmed.plans) {
		return conversation.ErrConflict
	}
	committed, err := confirmDevice(ctx, v, registry, ids, canSkipMissing, confirmed, persist)
	if committed {
		for _, id := range ids {
			getArchive(ctx, v, id, true)
		}
	}
	return err
}

func confirmDevice(ctx context.Context, v *Vaults, registry ports.VaultList, ids []string, canSkipMissing bool,
	confirmed DevicePreview, persist func(context.Context, retention.Policy) error) (bool, error) {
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
	current, err := getVaultIDs(ctx, registry, canSkipMissing)
	if err != nil {
		return false, err
	}
	if !slices.Equal(current, ids) {
		return false, conversation.ErrConflict
	}
	// An unavailable vault can be open already; it takes the policy too.
	others := getOtherArchives(v, ids)
	for _, a := range others {
		a.mu.Lock()
		defer a.mu.Unlock()
	}
	if err := persist(ctx, confirmed.policy); err != nil {
		return false, err
	}
	v.retention.policy = &confirmed.policy
	for _, a := range slices.Concat(archives, others) {
		a.policy = confirmed.policy
		a.notify()
	}
	return true, applyExpiry(ctx, archives)
}

func getOtherArchives(v *Vaults, ids []string) []*Archive {
	v.mu.Lock()
	defer v.mu.Unlock()
	var others []*Archive
	for id, a := range v.stores {
		if !slices.Contains(ids, id) {
			others = append(others, a)
		}
	}
	return others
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
