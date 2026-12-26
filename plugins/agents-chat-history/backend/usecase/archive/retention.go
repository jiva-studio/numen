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
		_, isProtected := a.active[id]
		if !policy.IsExpired(chat.Summary.LastMessageAt, now, isProtected) {
			continue
		}
		if err := checkRecord(ctx, a.records, id, chat); err != nil {
			if !isUnreadable(err) {
				return nil, err
			}
			a.reportSkipped(id, err)
			continue
		}
		expired = append(expired, id)
	}
	slices.Sort(expired)
	return expired, nil
}

// checkRecord reads the last turn of a chat and matches it against the catalog.
func checkRecord(ctx context.Context, records ports.Records, id string, chat conversation.Chat) error {
	turn, err := records.ReadTurn(ctx, id, len(chat.Turns)-1)
	if err != nil {
		return err
	}
	if turn.Summary.Revision != chat.Summary.Revision {
		return conversation.ErrConflict
	}
	return nil
}

// isUnreadable reports a failure of one chat's record, not of the store.
func isUnreadable(err error) bool {
	return errors.Is(err, host.ErrNotExist) || errors.Is(err, conversation.ErrCorrupt) || errors.Is(err, conversation.ErrConflict)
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
