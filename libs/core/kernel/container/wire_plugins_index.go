package container

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// pluginIndex removes the indexed sources of plugins from the vaults the host was lent.
type pluginIndex struct {
	lender *hostendpoint.Lender
}

// RemovePluginSources removes what the plugin published in every vault. Before a vault is lent
// there is no index to remove from.
func (p pluginIndex) RemovePluginSources(ctx context.Context, pluginID string) error {
	sources, vaults, err := p.open()
	if err != nil {
		return err
	}
	var failures []error
	for _, v := range vaults {
		failures = append(failures, sources.RemoveOwner(ctx, v, pluginID))
	}
	return errors.Join(failures...)
}

// removeAbsent removes what plugins that are disabled or not installed published. A host that
// lists no plugin removes nothing.
func (p pluginIndex) removeAbsent(ctx context.Context, plugins installedPlugins) error {
	installed := plugins.ListPlugins()
	if len(installed) == 0 {
		return nil
	}
	sources, vaults, err := p.open()
	if err != nil || sources == nil {
		return err
	}
	return sources.RemoveOwners(ctx, vaults, func(owner string) bool {
		_, isInstalled := getInstalledPluginDir(plugins, owner)
		return !isInstalled || !plugins.IsPluginEnabled(owner)
	})
}

func (p pluginIndex) open() (*pluginindex.PluginSources, []domain.Vault, error) {
	lent := p.lender.Get()
	if lent.Collections == nil || lent.Vault == nil {
		return nil, nil, nil
	}
	vaults, err := lent.Vault.Switch.GetVaults()
	return lent.Collections, vaults, err
}
