package archive

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// DeviceConfirmation binds the latest preview to a single-use token.
type DeviceConfirmation struct {
	mu      sync.Mutex
	token   string
	preview DevicePreview
}

func (d *DeviceConfirmation) GetPreview(ctx context.Context, vaults *Vaults, registry ports.VaultList, policy retention.Policy, createToken func() string) (string, int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	preview, err := GetDevicePreview(ctx, vaults, registry, policy)
	if err != nil {
		return "", 0, err
	}
	d.token = createToken()
	d.preview = preview
	return d.token, preview.GetCount(), nil
}

func (d *DeviceConfirmation) Confirm(ctx context.Context, vaults *Vaults, registry ports.VaultList, token string, persist func(context.Context, retention.Policy) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if token == "" || token != d.token {
		return conversation.ErrConflict
	}
	preview := d.preview
	d.token = ""
	d.preview = DevicePreview{policy: retention.Policy{}, plans: nil}
	return ApplyDevice(ctx, vaults, registry, preview, persist)
}
