package pluginindex

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// OpenIndex returns the sources to remove from and the vaults to look in, or neither while there is no
// index.
type OpenIndex func() (*PluginSources, []domain.Vault, error)

// InstalledPlugins is what the host knows of the plugins installed and switched on.
type InstalledPlugins interface {
	ListPlugins() []manifest.DiscoveredPlugin
	IsPluginEnabled(id string) bool
}

// Removal removes the indexed sources of plugins from every vault.
type Removal struct {
	open OpenIndex
}

// NewRemoval makes the use case.
func NewRemoval(open OpenIndex) *Removal { return &Removal{open: open} }

// RemovePluginSources removes what
func (u *Removal) RemovePluginSources(ctx context.Context, pluginID string) error {
	sources, vaults, err := u.open()
	if err != nil {
		return err
	}
	var failures []error
	for _, v := range vaults {
		failures = append(failures, sources.RemoveOwner(ctx, v, pluginID))
	}
	return errors.Join(failures...)
}

// RemoveAbsent removes what plugins that are switched off or not installed published. A host that
// lists no plugin, as one in safe mode, removes nothing.
func (u *Removal) RemoveAbsent(ctx context.Context, plugins InstalledPlugins, isSafeMode bool, report func(error)) {
	installed := plugins.ListPlugins()
	if isSafeMode || len(installed) == 0 {
		return
	}
	isAbsent := func(owner string) bool {
		return !plugins.IsPluginEnabled(owner) || !slices.ContainsFunc(installed, func(one manifest.DiscoveredPlugin) bool {
			return one.Manifest.ID == owner
		})
	}
	sources, vaults, err := u.open()
	for _, v := range vaults {
		err = errors.Join(err, removeOwners(ctx, sources, v, isAbsent))
	}
	if err != nil {
		report(err)
	}
}

func removeOwners(ctx context.Context, u *PluginSources, v domain.Vault, isRemoved func(owner string) bool) error {
	files, err := u.index.GetSourcesUnder(ctx, v.ID, "/plugin")
	if err != nil {
		return err
	}
	owners := make(map[string]bool)
	for _, file := range files {
		if key, ok := source.ParsePluginPath(file.Path); ok && isRemoved(key.Owner) {
			owners[key.Owner] = true
		}
	}
	for _, owner := range slices.Sorted(maps.Keys(owners)) {
		if err := u.RemoveOwner(ctx, v, owner); err != nil {
			return err
		}
	}
	return nil
}
