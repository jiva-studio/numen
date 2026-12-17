package sourcebridge

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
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

// Binding chooses the source by the setting search.source, opens it and subscribes to description changes.
// ReadSetting returns the value of the setting, empty where it is unset. ListInstalled returns the ids of the installed
// plugins that declare search.source. Chunks holds the chunk size of every source it opens.
type Binding struct {
	Activator     bridge.Activator
	Plugins       PluginAccess
	ReadSetting   func() (string, error)
	ListInstalled func() []string
	Descriptions  *Descriptions
	Chunks        *ChunkTokens
}

// ChooseSource returns the source the setting chooses among the enabled plugins that declare search.source.
func (b Binding) ChooseSource() (searchsource.Choice, error) {
	setting, err := b.ReadSetting()
	if err != nil {
		return searchsource.Choice{}, err
	}
	var offered []string
	for _, pluginID := range b.ListInstalled() {
		if b.isSource(pluginID) {
			offered = append(offered, pluginID)
		}
	}
	return searchsource.Choose(setting, offered), nil
}

// OpenSource opens the plugin pluginID as the source and holds its chunk size in Chunks. With isWatching it opens the
// source also when the plugin cannot describe it yet, as OpenWatching does; otherwise the first failed read of the
// description fails the opening, as with Open. An empty pluginID opens no source and asks no plugin: search is then
// full-text only.
func (b Binding) OpenSource(ctx context.Context, isWatching bool, pluginID string) (*Source, func() error, error) {
	if pluginID == "" {
		return nil, func() error { return nil }, nil
	}
	var source *Source
	var err error
	if isWatching {
		source, err = OpenWatching(ctx, b.Activator, b.Plugins, pluginID, b.Descriptions, nil)
	} else {
		source, err = Open(ctx, b.Activator, b.Plugins, pluginID, b.Descriptions)
	}
	if err != nil {
		return nil, func() error { return nil }, err
	}
	b.Chunks.follow(source)
	return source, source.Close, nil
}

func (b Binding) isSource(pluginID string) bool {
	found, isEnabled := b.Plugins.GetPlugin(pluginID)
	return isEnabled && found.Manifest.Capabilities.Has(bridge.CapabilitySearchSource)
}
