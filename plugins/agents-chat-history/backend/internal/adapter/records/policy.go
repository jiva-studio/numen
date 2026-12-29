package records

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
)

type storedPolicy struct {
	Unit  string `json:"unit"`
	Count int    `json:"count"`
}

// ReadPolicy returns the policy that keeps every chat for a vault with no setting, and ErrCorrupt for a damaged one,
// which is logged once.
func (s Store) ReadPolicy(ctx context.Context) (retention.Policy, error) {
	saved, err := readValue[storedPolicy](ctx, s.folder, retentionFile)
	if errors.Is(err, host.ErrNotExist) {
		return retention.Policy{}, nil
	}
	var policy retention.Policy
	if err == nil {
		policy, err = saved.decode()
	}
	if errors.Is(err, conversation.ErrCorrupt) {
		if _, isReported := s.reported.LoadOrStore(retentionFile, true); !isReported {
			slog.Warn("chat retention setting cannot be read", "error", err)
		}
	}
	return policy, err
}

func (p storedPolicy) decode() (retention.Policy, error) {
	policy, err := retention.ReadPolicy(p.Unit, p.Count)
	if err != nil || encodePolicy(policy) != p {
		return retention.Policy{}, fmt.Errorf("%w: %s", conversation.ErrCorrupt, retentionFile)
	}
	return policy, nil
}

func encodePolicy(policy retention.Policy) storedPolicy {
	unit, count := policy.GetSetting()
	return storedPolicy{Unit: unit, Count: count}
}

// SavePolicy writes a file for the policy that keeps every chat too, so it replaces a period set on another device.
func (s Store) SavePolicy(ctx context.Context, policy retention.Policy) error {
	return writeValue(ctx, s.folder, retentionFile, encodePolicy(policy))
}

// CreatePreviewToken returns a new random token, which binds a confirmation to one preview.
func CreatePreviewToken() string {
	return rand.Text()
}
