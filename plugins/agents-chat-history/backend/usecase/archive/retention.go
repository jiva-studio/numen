package archive

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
)

// RetentionPlan binds a preview to the vault, policy and revision that produced it.
type RetentionPlan struct {
	vaultID  string
	current  retention.Policy
	proposed retention.Policy
	revision uint64
	expired  []string
}

// GetCount returns the number of chats that would be removed now.
func (p RetentionPlan) GetCount() int {
	return len(p.expired)
}

// GetRetentionPreview checks the proposed policy without changing it or deleting chats.
func GetRetentionPreview(ctx context.Context, a *Archive, policy retention.Policy) (RetentionPlan, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return readRetentionPreview(ctx, a, policy)
}

func readRetentionPreview(ctx context.Context, a *Archive, policy retention.Policy) (RetentionPlan, error) {
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return RetentionPlan{}, err
	}
	expired, err := getExpiredChatIDs(ctx, a, catalog, policy)
	if err != nil {
		return RetentionPlan{}, err
	}
	return RetentionPlan{vaultID: a.vaultID, current: a.policy, proposed: policy, revision: catalog.Revision, expired: expired}, nil
}

// ApplyRetention checks the confirmed preview under the same guard as new messages.
func ApplyRetention(ctx context.Context, a *Archive, plan RetentionPlan) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if plan.vaultID != a.vaultID || plan.current != a.policy {
		return conversation.ErrConflict
	}
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return err
	}
	if catalog.Revision != plan.revision {
		return conversation.ErrConflict
	}
	expired, err := getExpiredChatIDs(ctx, a, catalog, plan.proposed)
	if err != nil {
		return err
	}
	if !slices.Equal(expired, plan.expired) {
		return conversation.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	a.policy = plan.proposed
	a.notify()
	return deleteExpired(ctx, a, &catalog, expired)
}

// CheckExpiry runs the same check as a history read for a foreground or scheduled refresh.
func CheckExpiry(ctx context.Context, a *Archive) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.readCatalog(ctx)
	return err
}

func (a *Archive) readCatalog(ctx context.Context) (conversation.Catalog, error) {
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil || a.policy == (retention.Policy{}) {
		return catalog, err
	}
	expired, err := getExpiredChatIDs(ctx, a, catalog, a.policy)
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
		if !policy.IsExpired(chat.Summary.LastMessageAt, now, a.active[id] != "") {
			continue
		}
		turn, err := a.records.ReadTurn(ctx, id, len(chat.Turns)-1, false)
		if err != nil {
			return nil, err
		}
		if turn.Summary.Revision != chat.Summary.Revision {
			return nil, conversation.ErrConflict
		}
		if turn.Status != conversation.Pending {
			expired = append(expired, id)
		}
	}
	slices.Sort(expired)
	return expired, nil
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
