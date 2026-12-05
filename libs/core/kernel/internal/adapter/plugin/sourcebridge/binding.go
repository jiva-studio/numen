package sourcebridge

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// CapabilityResolver finds the enabled plugin that provides a capability.
type CapabilityResolver interface {
	ResolveCapability(capability string) (manifest.DiscoveredPlugin, error)
}

// PluginAccess resolves the source provider and subscribes to its settings.
type PluginAccess struct {
	CapabilityResolver
	ConfigWatcher
}

// Binding opens the installation's source and subscribes to description changes. Chunks holds the chunk size
// of every source it opens.
type Binding struct {
	Activator    bridge.Activator
	Plugins      PluginAccess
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

// Open resolves the configured source and returns its initial description error to the caller.
func (b Binding) Open(ctx context.Context) (*Source, func() error, error) {
	return b.open(func(string) (*Source, error) { return Open(ctx, b.Activator, b.Plugins, b.Descriptions) })
}

// OpenWatching opens the source as Open does, also when the plugin cannot describe it yet. The source passes
// the outcome of each read of its description to WatchReadError.
func (b Binding) OpenWatching(ctx context.Context) (*Source, func() error, error) {
	source, closeSource, err := b.open(func(string) (*Source, error) {
		return OpenWatching(ctx, b.Activator, b.Plugins, b.Descriptions, nil)
	})
	if err != nil {
		return nil, func() error { return nil }, err
	}
	return source, closeSource, nil
}

func (b Binding) open(openSource func(string) (*Source, error)) (*Source, func() error, error) {
	found, err := b.Plugins.ResolveCapability(bridge.CapabilitySearchSource)
	if errors.Is(err, domain.ErrUnavailable) {
		return nil, func() error { return nil }, nil
	}
	if err != nil {
		return nil, nil, err
	}
	source, err := openSource(found.Manifest.ID)
	if err != nil {
		return nil, nil, err
	}
	return source, source.Close, nil
}
