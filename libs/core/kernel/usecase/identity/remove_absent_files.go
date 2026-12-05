package identity

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

type PluginLister interface {
	ListPlugins() []manifest.DiscoveredPlugin
}

// RemoveAbsentFiles removes the registry entries of the plugins whose backend requires the identity, in every vault:
// with no identity those plugins cannot fill them.
type RemoveAbsentFiles struct {
	plugins  PluginLister
	registry vaultport.AbsentFiles
}

// NewRemoveAbsentFiles returns the use case over the plugins and the registry. Without a registry it does nothing.
func NewRemoveAbsentFiles(plugins PluginLister, registry vaultport.AbsentFiles) *RemoveAbsentFiles {
	return &RemoveAbsentFiles{plugins: plugins, registry: registry}
}

// Execute removes the entries of every installed plugin that requires the identity.
func (u *RemoveAbsentFiles) Execute(ctx context.Context) error {
	if u.registry == nil {
		return nil
	}
	var providers []string
	for _, discovered := range u.plugins.ListPlugins() {
		if discovered.Manifest.Backend.HasRequirement(manifest.RequirementIdentity) {
			providers = append(providers, discovered.Manifest.ID)
		}
	}
	if len(providers) == 0 {
		return nil
	}
	return u.registry.RemoveAbsentFilesOfProviders(ctx, providers)
}
