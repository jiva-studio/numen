// Package besthealth reports health to the host as a courtesy: a report the host refuses is logged and never fails the
// work that raised it.
package besthealth

import (
	"context"
	"log/slog"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

// Health keeps the contract of ports.Health: Report and Clear return no error.
type Health struct{ inner ports.Health }

// New returns a Health that hands items to inner.
func New(inner ports.Health) *Health { return &Health{inner: inner} }

// Report raises the item and logs the error of the host.
func (h *Health) Report(ctx context.Context, item health.Item) error {
	if err := h.inner.Report(ctx, item); err != nil {
		slog.Warn("reporting a health item failed", "key", item.Key, "error", err)
	}
	return nil
}

// Clear removes the item and logs the error of the host.
func (h *Health) Clear(ctx context.Context, key string) error {
	if err := h.inner.Clear(ctx, key); err != nil {
		slog.Warn("clearing a health item failed", "key", key, "error", err)
	}
	return nil
}
