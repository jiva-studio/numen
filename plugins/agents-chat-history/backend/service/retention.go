package service

import (
	"context"
	"crypto/rand"
	"log/slog"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func (h *histories) deleteExpired(ctx context.Context) {
	// The host registry may become available after the plugin starts. Each vault checks its policy on access.
	if err := archive.RefreshRetention(ctx, h.vaults, h.registry); err != nil {
		slog.Warn("chat retention refresh failed", "error", err)
	}
}

func (h *histories) getRetention(ctx context.Context, _ struct{}) (api.RetentionSetting, error) {
	chats, err := h.getOpenArchive(ctx)
	if err != nil {
		return api.RetentionSetting{}, err
	}
	policy, err := archive.GetRetention(ctx, chats)
	if err != nil {
		return api.RetentionSetting{}, getError(err)
	}
	unit, count := policy.GetSetting()
	return api.RetentionSetting{Unit: unit, Count: count}, nil
}

func (h *histories) getRetentionPreview(ctx context.Context, req api.RetentionSetting) (api.PreviewRetentionResponse, error) {
	policy, err := retention.ReadPolicy(req.Unit, req.Count)
	if err != nil || req.Unit == "" {
		return api.PreviewRetentionResponse{}, getError(conversation.ErrInvalid)
	}
	chats, err := h.getOpenArchive(ctx)
	if err != nil {
		return api.PreviewRetentionResponse{}, err
	}
	token := rand.Text()
	count, err := archive.GetRetentionPreview(ctx, chats, policy, token)
	if err != nil {
		return api.PreviewRetentionResponse{}, getError(err)
	}
	return api.PreviewRetentionResponse{Token: token, AffectedCount: count}, nil
}

func (h *histories) confirmRetention(ctx context.Context, req api.ConfirmRetentionRequest) (api.RetentionSetting, error) {
	chats, err := h.getOpenArchive(ctx)
	if err != nil {
		return api.RetentionSetting{}, err
	}
	if err := archive.ConfirmRetention(ctx, chats, req.Token); err != nil {
		return api.RetentionSetting{}, getError(err)
	}
	return h.getRetention(ctx, struct{}{})
}

func (h *histories) refreshRetention(ctx context.Context, _ struct{}) (struct{}, error) {
	return struct{}{}, getError(archive.RefreshRetention(ctx, h.vaults, h.registry))
}
