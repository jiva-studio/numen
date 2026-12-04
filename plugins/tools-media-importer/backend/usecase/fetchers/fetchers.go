// Package fetchers holds the downloader and the fetch settings of the running plugin, and makes
// the downloader again once a setting about it changes.
package fetchers

import (
	"errors"
	"io"
	"sync"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
)

// Open makes the downloader that fetches with programs.
type Open func(programs fetch.Config) ports.Fetcher

// Holder serves the current downloader and settings to the links. A downloader that a settings update
// replaces may still serve a running fetch, so it is closed only with the holder.
type Holder struct {
	mu       sync.RWMutex
	open     Open
	values   values
	current  ports.Fetcher
	replaced []ports.Fetcher
}

// New returns a holder with the default settings, whose downloader open makes.
func New(open Open) *Holder {
	h := &Holder{mu: sync.RWMutex{}, open: open, values: getDefaultValues(), current: nil, replaced: nil}
	h.current = h.open(h.values.Programs)
	return h
}

// GetFetcher returns the current downloader.
func (h *Holder) GetFetcher() ports.Fetcher {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.current
}

func (h *Holder) GetSettings() fetch.Settings {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.values.Fetch
}

// UpdateConfig applies the setting values and makes the downloader again.
func (h *Holder) UpdateConfig(settings map[string]string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.values = parseValues(settings, h.values)
	h.replaced = append(h.replaced, h.current)
	h.current = h.open(h.values.Programs)
}

// Close closes the current downloader and every one it replaced, where they hold anything to close.
func (h *Holder) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	var errs []error
	for _, one := range append(h.replaced, h.current) {
		if closer, ok := one.(io.Closer); ok {
			errs = append(errs, closer.Close())
		}
	}
	h.replaced = nil
	return errors.Join(errs...)
}
