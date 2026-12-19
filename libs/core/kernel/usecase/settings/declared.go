package settings

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// AppDeclarations are the settings the shell declares.
type AppDeclarations interface {
	GetAppDeclaration() []manifest.Setting
}

// PluginInfos lists the plugins and the settings each declares.
type PluginInfos interface {
	GetPluginInfos() []plugin.Info
}

// PluginStates lists the plugins with the values in force of their settings resolved from stored, the values of each
// plugin by id and setting key of one state of the settings file, and not from the values the host applied so far.
type PluginStates interface {
	GetPluginInfosAt(stored map[string]map[string]any) []plugin.Info
}

// RegistryOptions lists the options a named registry offers to the settings that draw on it.
type RegistryOptions interface {
	// ListRegistryOptions returns the options, and false for a registry that is not known.
	ListRegistryOptions(name string) (manifest.SettingOptions, bool)
}
