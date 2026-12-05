package identity

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// PluginLister lists the plugins of the installation.
type PluginLister interface {
	ListPlugins() []manifest.DiscoveredPlugin
}

// AbsentRegistry holds the files that vaults list and do not hold, by the plugin that fills them.
type AbsentRegistry interface {
	RemoveAbsentFilesOfProviders(ctx context.Context, providers []string) error
}

// RemoveAbsentFiles removes the registry entries of the plugins whose backend requires the identity, in every vault:
// with no identity those plugins cannot fill them.
type RemoveAbsentFiles struct {
	plugins  PluginLister
	registry AbsentRegistry
}

// NewRemoveAbsentFiles returns the use case over the plugins and the registry. Without a registry it does nothing.
func NewRemoveAbsentFiles(plugins PluginLister, registry AbsentRegistry) *RemoveAbsentFiles {
	return &RemoveAbsentFiles{plugins: plugins, registry: registry}
}

// Execute removes the entries of every plugin that requires the identity, whether or not it is installed now.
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
