package plugin

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// TabKindPluginLister supplies the installed plugin inventory in host order.
type TabKindPluginLister interface{ GetPluginInfos() []plugindomain.Info }

// TabKindPluginLookup returns the manifest of an enabled plugin by id.
type TabKindPluginLookup interface {
	GetPlugin(id string) (manifest.DiscoveredPlugin, bool)
}

// EnabledTabKinds reads uncontested tab kinds from the enabled plugins of a host.
type EnabledTabKinds struct {
	Listing  TabKindPluginLister
	Resolver TabKindPluginLookup
}

// ListTabKinds returns the uncontested tab kinds declared by enabled plugins in host order.
func (e EnabledTabKinds) ListTabKinds() []plugindomain.TabKindEntry {
	var enabled []manifest.DiscoveredPlugin
	for _, info := range e.Listing.GetPluginInfos() {
		if discovered, isEnabled := e.Resolver.GetPlugin(info.ID); isEnabled {
			enabled = append(enabled, discovered)
		}
	}
	return plugindomain.ListTabKinds(enabled)
}

// TabKindHeads reads the indexed type and frontmatter of notes without touching files on disk.
type TabKindHeads interface {
	GetHeads(ctx context.Context, vaultID domain.VaultID, paths []string) (map[string]frontmatter.Head, error)
}

// TabKindEntries supplies the active tab kind declarations evaluated against note heads.
type TabKindEntries interface {
	ListTabKinds() []plugindomain.TabKindEntry
}

// TabKindContentTypes resolves a file path to the content type exposed in when conditions.
type TabKindContentTypes interface {
	GetContentType(path string) domain.ContentType
}

// TabKindWhenConfig supplies the settings map exposed as config in when conditions.
type TabKindWhenConfig interface{ GetWhenConfig() map[string]any }

// TabKinds resolves the tab kind each indexed note opens in without reading note files.
type TabKinds struct {
	heads   TabKindHeads
	choice  *plugindomain.TabKindChoice
	entries TabKindEntries
	types   TabKindContentTypes
	config  TabKindWhenConfig
}

// NewTabKinds builds a tab-kind resolver backed by indexed note heads and the domain choice rule.
func NewTabKinds(heads TabKindHeads, choice *plugindomain.TabKindChoice, entries TabKindEntries, types TabKindContentTypes, config TabKindWhenConfig) *TabKinds {
	return &TabKinds{heads: heads, choice: choice, entries: entries, types: types, config: config}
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
	kinds := t.entries.ListTabKinds()
	if len(heads) == 0 || len(kinds) == 0 {
		return map[string]string{}, nil
	}
	contentTypes := make(map[string]domain.ContentType, len(heads))
	for path := range heads {
		contentTypes[path] = t.types.GetContentType(path)
	}
	var config map[string]any
	if t.config != nil && t.choice.HasConfigCondition(kinds) {
		config = t.config.GetWhenConfig()
	}
	return t.choice.ChooseMany(kinds, contentTypes, config, heads), nil
}
