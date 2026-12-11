// Package tabkinds resolves tab kinds for indexed notes using the domain choice rule.
package tabkinds

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// PluginLister lists installed plugins.
type PluginLister interface {
	GetPluginInfos() []plugin.Info
}

// PluginLookup looks up an enabled plugin by id.
type PluginLookup interface {
	GetPlugin(id string) (manifest.DiscoveredPlugin, bool)
}

// EnabledTabKinds reads tab kinds from enabled plugins.
type EnabledTabKinds struct {
	listing  PluginLister
	resolver PluginLookup
}

// NewEnabledTabKinds creates a reader of tab kinds over the host plugin listing and resolver.
func NewEnabledTabKinds(listing PluginLister, resolver PluginLookup) EnabledTabKinds {
	return EnabledTabKinds{listing: listing, resolver: resolver}
}

// ListTabKinds returns the uncontested tab kinds declared by enabled plugins.
func (e EnabledTabKinds) ListTabKinds() []plugin.TabKindEntry {
	var enabled []manifest.DiscoveredPlugin
	for _, info := range e.listing.GetPluginInfos() {
		if discovered, isEnabled := e.resolver.GetPlugin(info.ID); isEnabled {
			enabled = append(enabled, discovered)
		}
	}
	return plugin.ListTabKinds(enabled)
}

// NoteHeads reads the type and frontmatter of notes from the index.
type NoteHeads interface {
	GetHeads(ctx context.Context, vaultID domain.VaultID, paths []string) (map[string]frontmatter.Head, error)
}

// PluginTabKinds lists the tab kinds declared by enabled plugins.
type PluginTabKinds interface {
	ListTabKinds() []plugin.TabKindEntry
}

// ContentTypes maps a file path to its content type.
type ContentTypes interface {
	GetContentType(path string) domain.ContentType
}

// WhenConfig supplies the settings exposed as config in when conditions.
type WhenConfig interface {
	GetWhenConfig() map[string]any
}

// TabKinds resolves the tab kind each indexed note opens in.
type TabKinds struct {
	heads   NoteHeads
	choice  *plugin.TabKindChoice
	entries PluginTabKinds
	types   ContentTypes
	config  WhenConfig
}

// New creates a tab-kind resolver over indexed note heads.
func New(
	heads NoteHeads,
	choice *plugin.TabKindChoice,
	entries PluginTabKinds,
	types ContentTypes,
	config WhenConfig,
) *TabKinds {
	return &TabKinds{
		heads:   heads,
		choice:  choice,
		entries: entries,
		types:   types,
		config:  config,
	}
}

// ListTabKinds answers by path, leaving out any path with no tab kind or no indexed note.
func (t *TabKinds) ListTabKinds(ctx context.Context, v domain.Vault, paths []string) (map[string]string, error) {
	if len(paths) == 0 || t.heads == nil {
		return map[string]string{}, nil
	}
	heads, err := t.heads.GetHeads(ctx, v.ID, paths)
	if err != nil {
		return nil, err
	}
	return t.choose(heads), nil
}

func (t *TabKinds) choose(heads map[string]frontmatter.Head) map[string]string {
	if len(heads) == 0 {
		return map[string]string{}
	}
	kinds := t.entries.ListTabKinds()
	if len(kinds) == 0 {
		return map[string]string{}
	}
	contentTypes := make(map[string]domain.ContentType, len(heads))
	for path := range heads {
		contentTypes[path] = t.types.GetContentType(path)
	}
	var config map[string]any
	if t.config != nil && t.choice.HasConfigCondition(kinds) {
		config = t.config.GetWhenConfig()
	}
	return t.choice.ChooseMany(kinds, contentTypes, config, heads)
}
