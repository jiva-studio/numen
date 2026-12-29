package archive

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

func getRetentionPlan(ctx context.Context, a *Archive, policy retention.Policy) (retention.Plan, error) {
	current, err := readPolicy(ctx, a.records)
	if err != nil {
		return retention.Plan{}, err
	}
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return retention.Plan{}, err
	}
	expired, err := getExpiredChatIDs(ctx, a, catalog, policy)
	if err != nil {
		return retention.Plan{}, err
	}
	return retention.Plan{Current: current, Proposed: policy, Revision: catalog.Revision, Expired: expired}, nil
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
	expired, err := getExpiredChatIDs(ctx, a, catalog, a.appliedPolicy)
	if err != nil {
		return conversation.Catalog{}, err
	}
	due, err := checkWaits(ctx, a, &catalog, expired)
	if err != nil {
		return conversation.Catalog{}, err
	}
	if err := deleteExpired(ctx, a, &catalog, due); err != nil {
		return conversation.Catalog{}, err
	}
	return catalog, nil
}

// checkWaits returns the expired chats whose wait is over, and keeps the waits of the expired chats only.
func checkWaits(ctx context.Context, a *Archive, catalog *conversation.Catalog, expired []string) ([]string, error) {
	// The monotonic clock stops while the device sleeps, and Round removes it.
	now := a.clock.Now().UTC().Round(0)
	a.expiryRun = a.expiryRun.AddCheck(now)
	waits := make(map[string]retention.Wait, len(expired))
	var due []string
	for _, id := range expired {
		waits[id] = catalog.Waits[id].AddCheck(now)
		if waits[id].IsOver(now) && a.expiryRun.IsSettled() {
			due = append(due, id)
		}
	}
	if maps.Equal(waits, catalog.Waits) {
		return due, nil
	}
	catalog.Waits = waits
	return due, a.records.SaveCatalog(ctx, *catalog)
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
