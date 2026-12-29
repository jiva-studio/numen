package archive

import (
	"context"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
)

// retentionProposal is the last preview of a vault. Its token confirms it once.
type retentionProposal struct {
	token string
	plan  retention.Plan
}

// GetRetention returns the policy of the vault. A damaged setting keeps every chat.
func GetRetention(ctx context.Context, a *Archive) (retention.Policy, error) {
	return readPolicy(ctx, a.records)
}

// GetRetentionPreview returns how many chats the policy deletes now, and binds the token to them.
func GetRetentionPreview(ctx context.Context, a *Archive, policy retention.Policy, token string) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	plan, err := getRetentionPlan(ctx, a, policy)
	if err != nil {
		return 0, err
	}
	a.proposal = &retentionProposal{token: token, plan: plan}
	return len(plan.Expired), nil
}

// ConfirmRetention saves the policy of the preview and deletes its chats at once. It returns ErrConflict where the
// setting or the chats changed after the preview.
func ConfirmRetention(ctx context.Context, a *Archive, token string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.proposal == nil || token != a.proposal.token {
		return conversation.ErrConflict
	}
	confirmed := a.proposal.plan
	a.proposal = nil
	plan, err := getRetentionPlan(ctx, a, confirmed.Proposed)
	if err != nil {
		return err
	}
	if !plan.IsEqual(confirmed) {
		return conversation.ErrConflict
	}
	if err := a.records.SavePolicy(ctx, confirmed.Proposed); err != nil {
		return err
	}
	a.notify()
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return err
	}
	return deleteExpired(ctx, a, &catalog, plan.Expired)
}
