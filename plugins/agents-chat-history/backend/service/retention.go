package service

import (
	"context"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/policyfile"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

type deviceRetention struct {
	registry     ports.VaultList
	store        policyfile.Store
	confirmation *archive.DeviceConfirmation
}

func (h *histories) restoreRetention(policy retention.Policy) {
	// The host registry may become available after the plugin starts. Each vault checks its policy on access.
	if err := archive.SetRetention(context.Background(), h.vaults, h.retention.registry, policy); err != nil {
		policyfile.ReportRefreshError(err)
	}
}

func (h *histories) getRetention(context.Context, struct{}) (api.RetentionSetting, error) {
	unit, count := archive.GetRetention(h.vaults).GetSetting()
	return api.RetentionSetting{Unit: unit, Count: count}, nil
}

func (h *histories) getRetentionPreview(ctx context.Context, req api.RetentionSetting) (api.PreviewRetentionResponse, error) {
	policy, err := retention.ReadPolicy(req.Unit, req.Count)
	if err != nil || req.Unit == "" {
		return api.PreviewRetentionResponse{}, getError(conversation.ErrInvalid)
	}
	device := &h.retention
	token, count, err := device.confirmation.GetPreview(ctx, h.vaults, device.registry, policy, policyfile.CreateToken)
	if err != nil {
		return api.PreviewRetentionResponse{}, getError(err)
	}
	return api.PreviewRetentionResponse{Token: token, AffectedCount: count}, nil
}

func (h *histories) confirmRetention(ctx context.Context, req api.ConfirmRetentionRequest) (api.RetentionSetting, error) {
	device := &h.retention
	if err := device.confirmation.Confirm(ctx, h.vaults, device.registry, req.Token, device.store.Save); err != nil {
		return api.RetentionSetting{}, getError(err)
	}
	return h.getRetention(ctx, struct{}{})
}

func (h *histories) refreshRetention(ctx context.Context, _ struct{}) (struct{}, error) {
	return struct{}{}, getError(archive.RefreshRetention(ctx, h.vaults, h.retention.registry))
}
