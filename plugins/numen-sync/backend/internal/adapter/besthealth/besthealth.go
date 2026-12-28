// Package besthealth reports health to the host as a courtesy: a report the host refuses is logged and
// never fails the work that raised it.
package besthealth

import (
	"context"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Health keeps the contract of ports.Health: Report and Clear return no error. It keeps the keys of the items it
// raised and did not clear, and those at error severity in the order they were raised. It is safe for concurrent use.
type Health struct {
	inner  ports.Health
	warn   func(message string, err error)
	mu     sync.Mutex
	errors []health.Item
	raised map[string]struct{}
}

// New returns a Health that hands items to inner and passes its errors to warn.
func New(inner ports.Health, warn func(message string, err error)) *Health {
	return &Health{inner: inner, warn: warn, mu: sync.Mutex{}, errors: nil, raised: map[string]struct{}{}}
}

// Report raises the item and logs the error of the host.
func (h *Health) Report(ctx context.Context, item health.Item) error {
	h.keep(item)
	if err := h.inner.Report(ctx, item); err != nil {
		h.warn("reporting the health item "+item.Key+" failed", err)
	}
	return nil
}

// Clear removes the item and logs the error of the host.
func (h *Health) Clear(ctx context.Context, key string) error {
	h.drop(key)
	if err := h.inner.Clear(ctx, key); err != nil {
		h.warn("clearing the health item "+key+" failed", err)
	}
	return nil
}

// Warn logs the technical cause of an item.
func (h *Health) Warn(message string, err error) { h.warn(message, err) }

// ClearVault clears the items at error severity raised for the vault.
func (h *Health) ClearVault(ctx context.Context, id domain.VaultID) error {
	h.mu.Lock()
	var keys []string
	for _, item := range h.errors {
		if healthkey.IsOf(item.Key, string(id)) {
			keys = append(keys, item.Key)
		}
	}
	h.mu.Unlock()
	for _, key := range keys {
		if err := h.Clear(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

// GetError returns the text of the first item at error severity that is raised and its params, empty when there is none.
func (h *Health) GetError() (text string, params map[string]string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.errors) == 0 {
		return "", nil
	}
	return h.errors[0].Text, h.errors[0].Params
}

// IsRaised reports whether an item is raised under the key.
func (h *Health) IsRaised(key string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, isRaised := h.raised[key]
	return isRaised
}

func (h *Health) drop(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.raised, key)
	h.errors = slices.DeleteFunc(h.errors, func(one health.Item) bool { return one.Key == key })
}

func (h *Health) keep(item health.Item) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.raised[item.Key] = struct{}{}
	at := slices.IndexFunc(h.errors, func(one health.Item) bool { return one.Key == item.Key })
	switch {
	case item.Severity != health.Error && at >= 0:
		h.errors = slices.Delete(h.errors, at, at+1)
	case item.Severity == health.Error && at >= 0:
		h.errors[at] = item
	case item.Severity == health.Error:
		h.errors = append(h.errors, item)
	}
}
