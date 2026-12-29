package archive

import (
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// retentionPlan binds a preview to the policy and the revision that produced it.
type retentionPlan struct {
	current  retention.Policy
	proposed retention.Policy
	revision uint64
	expired  []string
}

func (p retentionPlan) isEqual(other retentionPlan) bool {
	return p.current == other.current && p.proposed == other.proposed && p.revision == other.revision &&
		slices.Equal(p.expired, other.expired)
}

func getRetentionPlan(ctx context.Context, a *Archive, policy retention.Policy) (retentionPlan, error) {
	current, err := readPolicy(ctx, a.records)
	if err != nil {
		return retentionPlan{}, err
	}
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return retentionPlan{}, err
	}
	expired, err := getExpiredChatIDs(ctx, a, catalog, policy)
	if err != nil {
		return retentionPlan{}, err
	}
	return retentionPlan{current: current, proposed: policy, revision: catalog.Revision, expired: expired}, nil
}

func readPolicy(ctx context.Context, policies ports.Policies) (retention.Policy, error) {
	policy, err := policies.ReadPolicy(ctx)
	if errors.Is(err, conversation.ErrCorrupt) {
		return retention.Policy{}, nil
	}
	return policy, err
}

// CheckExpiry runs the same check as a history read for a foreground or scheduled refresh.
func CheckExpiry(ctx context.Context, a *Archive) error {
	_, err := checkExpiry(ctx, a)
	return err
}

func checkExpiry(ctx context.Context, a *Archive) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.readCatalog(ctx)
	return a.appliedPolicy != (retention.Policy{}), err
}

func (a *Archive) readCatalog(ctx context.Context) (conversation.Catalog, error) {
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return conversation.Catalog{}, err
	}
	// Another device can change the setting at any time, so each check reads it again.
	a.appliedPolicy, err = readPolicy(ctx, a.records)
	if err != nil {
		return conversation.Catalog{}, err
	}
	if a.appliedPolicy == (retention.Policy{}) {
		return catalog, nil
	}
	expired, err := getExpiredChatIDs(ctx, a, catalog, a.appliedPolicy)
	if err != nil {
		return conversation.Catalog{}, err
	}
	if err := deleteExpired(ctx, a, &catalog, expired); err != nil {
		return conversation.Catalog{}, err
	}
	return catalog, nil
}

func getExpiredChatIDs(ctx context.Context, a *Archive, catalog conversation.Catalog, policy retention.Policy) ([]string, error) {
	now := a.clock.Now().UTC()
	var expired []string
	for id, chat := range catalog.Chats {
		_, isProtected := a.active[id]
		if !policy.IsExpired(chat.Summary.LastMessageAt, now, isProtected) {
			continue
		}
		if err := checkRecord(ctx, a.records, id, chat); err != nil {
			if !isUnreadable(err) {
				return nil, err
			}
			a.records.ReportSkipped(id, err)
			continue
		}
		expired = append(expired, id)
	}
	slices.Sort(expired)
	return expired, nil
}

func checkRecord(ctx context.Context, records ports.RecordReader, id string, chat conversation.Chat) error {
	_, err := records.ReadTurn(ctx, id, chat.Turns[len(chat.Turns)-1].RunID)
	return err
}

func isUnreadable(err error) bool {
	return errors.Is(err, host.ErrNotExist) || errors.Is(err, conversation.ErrCorrupt)
}

func deleteExpired(ctx context.Context, a *Archive, catalog *conversation.Catalog, ids []string) error {
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := deleteChat(ctx, a, catalog, id); err != nil {
			return err
		}
	}
	return nil
}
