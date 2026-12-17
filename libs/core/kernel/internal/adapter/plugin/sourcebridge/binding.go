package sourcebridge

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// PluginLookup finds an enabled plugin by its id.
type PluginLookup interface {
	GetPlugin(id string) (manifest.DiscoveredPlugin, bool)
}

// PluginAccess finds the chosen source plugin and subscribes to its settings.
type PluginAccess struct {
	PluginLookup
	ConfigWatcher
}

// Binding opens the source the setting search.source chooses and subscribes to description changes. ReadChoice
// returns the id of the chosen plugin, and an empty id where the setting chooses none. Chunks holds the chunk size
// of every source it opens.
type Binding struct {
	Activator    bridge.Activator
	Plugins      PluginAccess
	ReadChoice   func() (string, error)
	Descriptions *Descriptions
	Chunks       *ChunkTokens
}

// OpenSource opens the source as OpenWatching does when isWatching is set and as Open does otherwise, and
// holds its chunk size in Chunks.
func (b Binding) OpenSource(ctx context.Context, isWatching bool) (*Source, func() error, error) {
	open := b.Open
	if isWatching {
		open = b.OpenWatching
	}
	source, closeSource, err := open(ctx)
	if source != nil {
		b.Chunks.follow(source)
	}
	return source, closeSource, err
}

// Open opens the chosen source and returns its initial description error to the caller.
func (b Binding) Open(ctx context.Context) (*Source, func() error, error) {
	return b.open(func(pluginID string) (*Source, error) {
		return Open(ctx, b.Activator, b.Plugins, pluginID, b.Descriptions)
	})
}

// OpenWatching opens the source as Open does, also when the plugin cannot describe it yet. The source passes
// the outcome of each read of its description to WatchReadError.
func (b Binding) OpenWatching(ctx context.Context) (*Source, func() error, error) {
	source, closeSource, err := b.open(func(pluginID string) (*Source, error) {
		return OpenWatching(ctx, b.Activator, b.Plugins, pluginID, b.Descriptions, nil)
	})
	if err != nil {
		return nil, func() error { return nil }, err
	}
	return source, closeSource, nil
}

// open opens no source where the setting chooses none, or chooses a plugin that is not installed, is switched off
// or does not declare search.source: search is then full-text only, and no other plugin is asked.
func (b Binding) open(openSource func(string) (*Source, error)) (*Source, func() error, error) {
	pluginID, err := b.ReadChoice()
	if err != nil {
		return nil, nil, err
	}
	if !b.isSource(pluginID) {
		return nil, func() error { return nil }, nil
	}
	source, err := openSource(pluginID)
	if err != nil {
		return nil, nil, err
	}
	return source, source.Close, nil
}

func (b Binding) isSource(pluginID string) bool {
	if pluginID == "" {
		return false
	}
	found, isEnabled := b.Plugins.GetPlugin(pluginID)
	return isEnabled && found.Manifest.Capabilities.Has(bridge.CapabilitySearchSource)
}
