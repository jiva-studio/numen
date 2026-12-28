// Package pluginmanifest lists what the manifests of the enabled plugins declare: commands, handlers,
// triggers, slot entries and tab kinds, and the parts of one plugin. It starts no plugin.
package pluginmanifest

import (
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// PluginLookup finds the installed plugin by ID.
type PluginLookup interface {
	GetPlugin(id string) (manifest.DiscoveredPlugin, bool)
}

// Host provides the plugins, their manifests and whether the host holds one suspended.
type Host interface {
	GetPluginInfos() []plugindomain.Info
	GetPlugin(id string) (manifest.DiscoveredPlugin, bool)
	PluginSuspensions
	PluginAvailability
}

// PluginResolver finds the installed plugin by ID and reports whether a call to it starts its process.
type PluginResolver interface {
	PluginLookup
	PluginAvailability
}

// Manifests is the manifests of the plugins the host holds.
type Manifests struct {
	host Host
}

// New lists over the plugins of the host.
func New(host Host) Manifests {
	return Manifests{host: host}
}

// Open creates manifest readers from the plugin host capabilities they need.
func Open(
	lister PluginLister,
	resolver PluginResolver,
	failures PluginFailures,
) Manifests {
	return New(host{PluginLister: lister, PluginResolver: resolver, PluginFailures: failures})
}

type host struct {
	PluginLister
	PluginResolver
	PluginFailures
}

// ListCommands lists the commands the manifests of the enabled plugins declare. No plugin is started.
func (m Manifests) ListCommands() []plugindomain.CommandEntry {
	var found []plugindomain.CommandEntry
	for _, info := range m.host.GetPluginInfos() {
		plugin, isEnabled := m.host.GetPlugin(info.ID)
		if !isEnabled {
			continue
		}
		for _, command := range plugin.Manifest.Contributes.Commands {
			found = append(found, plugindomain.CommandEntry{
				PluginID: plugin.Manifest.ID, PluginName: plugin.Manifest.Name, Command: command,
			})
		}
	}
	return found
}

// ListTabKinds lists the tab kinds the manifests of the enabled plugins declare. A plugin that declares a
// tab kind, a reader or a type of dropped data an earlier plugin already declares is left out whole.
// No plugin is started.
func (m Manifests) ListTabKinds() []plugindomain.TabKindEntry {
	return plugindomain.ListTabKinds(listEnabledPlugins(m.host))
}

func listEnabledPlugins(host Host) []manifest.DiscoveredPlugin {
	var enabled []manifest.DiscoveredPlugin
	for _, info := range host.GetPluginInfos() {
		if plugin, isEnabled := host.GetPlugin(info.ID); isEnabled {
			enabled = append(enabled, plugin)
		}
	}
	return enabled
}

func (m Manifests) listUncontestedPlugins() []manifest.DiscoveredPlugin {
	return plugindomain.FilterUncontestedPlugins(listEnabledPlugins(m.host))
}

// ListSlots lists the slot entries the manifests of the enabled plugins declare. No plugin is started.
func (m Manifests) ListSlots() []plugindomain.SlotEntry {
	var found []plugindomain.SlotEntry
	for _, info := range m.host.GetPluginInfos() {
		plugin, isEnabled := m.host.GetPlugin(info.ID)
		if !isEnabled {
			continue
		}
		for _, entry := range plugin.Manifest.Contributes.Slots {
			found = append(found, plugindomain.SlotEntry{PluginID: plugin.Manifest.ID, Entry: entry})
		}
	}
	return found
}

// ListSlotPoints lists the slots the manifests of the enabled plugins draw. No plugin is started.
func (m Manifests) ListSlotPoints() []plugindomain.SlotPointEntry {
	var found []plugindomain.SlotPointEntry
	for _, info := range m.host.GetPluginInfos() {
		plugin, isEnabled := m.host.GetPlugin(info.ID)
		if !isEnabled {
			continue
		}
		for _, point := range plugin.Manifest.Contributes.SlotPoints {
			found = append(found, plugindomain.SlotPointEntry{PluginID: plugin.Manifest.ID, Point: point})
		}
	}
	return found
}

// ListKeybindings lists the keybindings the manifests of the enabled plugins declare. No plugin is started.
func (m Manifests) ListKeybindings() []plugindomain.KeybindingEntry {
	var found []plugindomain.KeybindingEntry
	for _, info := range m.host.GetPluginInfos() {
		plugin, isEnabled := m.host.GetPlugin(info.ID)
		if !isEnabled {
			continue
		}
		for _, entry := range plugin.Manifest.Contributes.Keybindings {
			found = append(found, plugindomain.KeybindingEntry{PluginID: plugin.Manifest.ID, Keybinding: entry})
		}
	}
	return found
}

// ListHandlers lists the handlers the manifests of the enabled plugins declare, each as a command under
// the full id of its shared command. No plugin is started.
func (m Manifests) ListHandlers() []plugindomain.CommandEntry {
	var found []plugindomain.CommandEntry
	for _, info := range m.host.GetPluginInfos() {
		plugin, isEnabled := m.host.GetPlugin(info.ID)
		if !isEnabled {
			continue
		}
		contracts := listContracts(plugin.Manifest)
		for _, handler := range plugin.Manifest.Contributes.Handlers {
			found = append(found, plugindomain.CommandEntry{
				PluginID: plugin.Manifest.ID, PluginName: plugin.Manifest.Name,
				Command: manifest.Command{
					ID: handler.Command, Title: handler.Title, When: handler.When,
					Arguments: manifest.GetSharedCommandArguments(handler.Command),
				},
				Contracts: contracts,
			})
		}
	}
	return found
}

func listContracts(declared manifest.Manifest) []string {
	var contracts []string
	for _, one := range declared.Contributes.ConnectionTypes {
		for _, operation := range one.Operations {
			if contract := settingsdomain.GetContract(operation); !slices.Contains(contracts, contract) {
				contracts = append(contracts, contract)
			}
		}
	}
	return contracts
}

// ListTriggers lists the triggers the manifests of the enabled plugins declare, leaving out those of a
// plugin the host holds suspended. No plugin is started.
func (m Manifests) ListTriggers() []plugindomain.TriggerEntry {
	var found []plugindomain.TriggerEntry
	for _, info := range m.host.GetPluginInfos() {
		plugin, isEnabled := m.host.GetPlugin(info.ID)
		if !isEnabled || m.host.IsPluginSuspended(info.ID) {
			continue
		}
		for _, trigger := range plugin.Manifest.Contributes.Triggers {
			found = append(found, plugindomain.TriggerEntry{PluginID: plugin.Manifest.ID, Trigger: trigger})
		}
	}
	return found
}

// GetParts says what the enabled plugin of the id has, and whether the host holds it suspended.
func (m Manifests) GetParts(pluginID string) plugindomain.Parts {
	plugin, isEnabled := m.host.GetPlugin(pluginID)
	if !isEnabled {
		return plugindomain.Parts{}
	}
	return plugindomain.Parts{
		HasBackend: plugin.Manifest.Backend.HasEntrypoint(), HasFrontend: plugin.Manifest.Frontend.IsDeclared(),
		IsSuspended: m.host.IsPluginSuspended(pluginID), HasUnmetRequirement: !m.host.CanServe(pluginID),
		Name: plugin.Manifest.Name, TextKinds: listTextKinds(plugin), EnglishTexts: plugin.EnglishTexts,
	}
}

func listTextKinds(plugin manifest.DiscoveredPlugin) map[string]string {
	if len(plugin.Manifest.Contributes.TextKinds) == 0 {
		return nil
	}
	titles := make(map[string]string, len(plugin.Manifest.Contributes.TextKinds))
	for _, one := range plugin.Manifest.Contributes.TextKinds {
		titles[one.Kind] = plugin.EnglishTexts.GetText(one.Title)
	}
	return titles
}

// ListFrontendPluginIDs lists the ids of the plugins that have a frontend, in the order of the host.
func (m Manifests) ListFrontendPluginIDs() []string {
	infos := m.host.GetPluginInfos()
	ids := make([]string, 0, len(infos))
	for _, info := range infos {
		if info.HasFrontend {
			ids = append(ids, info.ID)
		}
	}
	return ids
}

func listSearchFunctions(plugins []manifest.DiscoveredPlugin) []searchquery.Function {
	var found []searchquery.Function
	for _, plugin := range plugins {
		found = append(found, convertSearchFunctions(plugin.Manifest.ID, plugin.Manifest.Contributes.SearchFunctions)...)
	}
	return found
}

// ListReaderTypes lists the content types the readers of the enabled plugins declare, in the order of the
// plugins and of their readers. A plugin whose contributions conflict with an earlier plugin's is left out
// whole. No plugin is started.
func (m Manifests) ListReaderTypes() []domain.ContentType {
	var found []domain.ContentType
	for _, plugin := range m.listUncontestedPlugins() {
		for _, handler := range plugin.Manifest.Contributes.Readers.ListContentHandlers(plugin.Manifest.ID) {
			found = append(found, handler.Type)
		}
	}
	return found
}

// GetSearchCatalog returns the catalog a query names its functions from: the built-in functions, with the kinds
// ListReaderTypes lists, followed by the query functions the manifests of the enabled, uncontested plugins
// declare, in the order of the plugins. No plugin is started.
func (m Manifests) GetSearchCatalog() searchquery.Catalog {
	return searchquery.MergeCatalog(
		searchquery.CreateCatalog(searchquery.ListKinds(m.ListReaderTypes())), listSearchFunctions(m.listUncontestedPlugins()),
	)
}
