package service

import (
	"context"
	"crypto/rand"
	"log/slog"
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/policyfile"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

type deviceRetention struct {
	registry ports.VaultList
	store    policyfile.Store
	mu       sync.Mutex
	token    string
	preview  archive.DevicePreview
}

func (h *histories) restoreRetention(policy retention.Policy) {
	// The host registry may become available after the plugin starts. Each vault checks its policy on access.
	if err := h.vaults.SetRetention(context.Background(), h.retention.registry, policy); err != nil {
		slog.Warn("chat retention refresh failed", "error", err)
	}
}

func (h *histories) getRetention(context.Context, struct{}) (api.RetentionSetting, error) {
	unit, count := h.vaults.GetRetention().GetSetting()
	return api.RetentionSetting{Unit: unit, Count: count}, nil
}

func (h *histories) previewRetention(ctx context.Context, req api.RetentionSetting) (api.PreviewRetentionResponse, error) {
	policy, err := retention.ReadPolicy(req.Unit, req.Count)
	if err != nil || req.Unit == "" {
		return api.PreviewRetentionResponse{}, getError(conversation.ErrInvalid)
	}
	device := &h.retention
	device.mu.Lock()
	defer device.mu.Unlock()
	preview, err := h.vaults.GetDevicePreview(ctx, device.registry, policy)
	if err != nil {
		return api.PreviewRetentionResponse{}, getError(err)
	}
	device.token = rand.Text()
	device.preview = preview
	return api.PreviewRetentionResponse{Token: device.token, AffectedCount: preview.GetCount()}, nil
}

func (h *histories) confirmRetention(ctx context.Context, req api.ConfirmRetentionRequest) (api.RetentionSetting, error) {
	device := &h.retention
	device.mu.Lock()
	defer device.mu.Unlock()
	if req.Token == "" || req.Token != device.token {
		return api.RetentionSetting{}, getError(conversation.ErrConflict)
	}
	preview := device.preview
	device.token = ""
	device.preview = archive.DevicePreview{}
	if err := h.vaults.ApplyDevice(ctx, device.registry, preview, device.store.Save); err != nil {
		return api.RetentionSetting{}, getError(err)
	}
	return h.getRetention(ctx, struct{}{})
}

func (h *histories) refreshRetention(ctx context.Context, _ struct{}) (struct{}, error) {
	return struct{}{}, getError(h.vaults.RefreshRetention(ctx, h.retention.registry))
}
