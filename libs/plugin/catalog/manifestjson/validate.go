package manifestjson

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/searchfunction"
	"github.com/jiva-studio/numen/libs/plugin/catalog/semver"
)

func listIssues(m manifest.Manifest) []error {
	var issues []error
	issues = append(issues, listIdentityIssues(m)...)
	issues = append(issues, m.Protocol.ListIssues()...)
	issues = append(issues, m.Capabilities.ListIssues()...)
	issues = append(issues, m.ActivationEvents.ListIssues()...)
	issues = append(issues, m.Backend.ListIssues()...)
	issues = append(issues, listBackendlessIssues(m)...)
	issues = append(issues, m.Permissions.ListIssues()...)
	issues = append(issues, listConnectionsUseIssues(m)...)
	issues = append(issues, m.Dependencies.ListIssues()...)
	issues = append(issues, m.Services.ListIssues()...)
	issues = append(issues, m.Contributes.NoteTypes.ListIssues()...)
	issues = append(issues, m.Contributes.Commands.ListIssues()...)
	issues = append(issues, listCommandPermissionIssues(m)...)
	issues = append(issues, listSettingsPageIssues(m)...)
	issues = append(issues, listContributionIssues(m)...)
	issues = append(issues, m.Settings.ListIssues()...)
	issues = append(issues, listOptionDependencyIssues(m)...)
	issues = append(issues, m.Legal.ListIssues()...)
	issues = append(issues, m.VaultData.ListIssues()...)
	return append(issues, listServiceNameIssues(m)...)
}

func listIdentityIssues(m manifest.Manifest) []error {
	var issues []error
	switch {
	case strings.TrimSpace(m.ID) == "":
		issues = append(issues, manifest.ErrEmptyID)
	case !manifest.IsValidID(m.ID):
		issues = append(issues, fmt.Errorf("%w: %q", manifest.ErrInvalidID, m.ID))
	}
	if strings.TrimSpace(m.Name) == "" {
		issues = append(issues, manifest.ErrEmptyName)
	}
	switch {
	case strings.TrimSpace(m.Version) == "":
		issues = append(issues, manifest.ErrEmptyVersion)
	case !semver.IsValid(m.Version):
		issues = append(issues, fmt.Errorf("%w: %q", semver.ErrInvalid, m.Version))
	}
	return issues
}

func listBackendlessIssues(m manifest.Manifest) []error {
	if m.Backend.IsDeclared() {
		return nil
	}
	fields := []struct {
		name       string
		isDeclared bool
	}{
		{"activationEvents", len(m.ActivationEvents) > 0},
		{"services", len(m.Services) > 0},
		{"runtime dependencies", slices.ContainsFunc(m.Dependencies, func(d manifest.DependencyRequirement) bool { return d.Kind == manifest.DependencyKindRuntime })},
		{"contributes.triggers", len(m.Contributes.Triggers) > 0},
		{"contributes.connectionTypes", len(m.Contributes.ConnectionTypes) > 0},
		{"contributes.searchFunctions", len(m.Contributes.SearchFunctions.Functions) > 0},
	}
	var issues []error
	for _, field := range fields {
		if field.isDeclared {
			issues = append(issues, fmt.Errorf("%w: %s", manifest.ErrNoBackend, field.name))
		}
	}
	return issues
}

func listConnectionsUseIssues(m manifest.Manifest) []error {
	var issues []error
	for _, operation := range m.Permissions.ListConnectionsUse() {
		for _, s := range m.Settings {
			if s.Type == manifest.SettingTypeConnections && slices.Contains(s.Operations, operation) {
				issues = append(issues, fmt.Errorf("%w: %s, and the setting %s holds rows for the operation",
					manifest.ErrInvalidPermission, manifest.FormatConnectionsUse(operation), s.Key))
			}
		}
	}
	return issues
}

func listCommandPermissionIssues(m manifest.Manifest) []error {
	var issues []error
	for _, command := range m.Contributes.Commands {
		if command.Permission == "" || !slices.Contains(manifest.ListPluginPermissions(), command.Permission) || m.Permissions.Has(command.Permission) {
			continue
		}
		issues = append(issues, fmt.Errorf("%w: %q: %w: %s is missing from permissions",
			manifest.ErrInvalidCommand, command.ID, manifest.ErrInvalidPermission, command.Permission))
	}
	return issues
}

func listSettingsPageIssues(m manifest.Manifest) []error {
	var issues []error
	if len(m.SettingsViews) > 0 && !m.Frontend.IsDeclared() {
		issues = append(issues, fmt.Errorf("%w: the plugin declares settings views and has no frontend to draw them", manifest.ErrInvalidSettingsView))
	}
	issues = append(issues, m.SettingsViews.ListIssues()...)
	issues = append(issues, m.SettingsTabs.ListIssues()...)
	for _, view := range m.SettingsViews {
		if view.Tab != "" && !m.SettingsTabs.Has(view.Tab) {
			issues = append(issues, fmt.Errorf("%w: %q names the tab %q, which the manifest does not declare", manifest.ErrInvalidSettingsView, view.ID, view.Tab))
		}
	}
	issues = append(issues, m.SettingGroups.ListIssues()...)
	for _, setting := range m.Settings {
		if setting.Group != "" && !m.SettingGroups.Has(setting.Group) {
			issues = append(issues, fmt.Errorf("%w: %s names the group %q, which the manifest does not declare", manifest.ErrInvalidSettingGroup, setting.Key, setting.Group))
		}
	}
	return issues
}

func listContributionIssues(m manifest.Manifest) []error {
	c := m.Contributes
	var issues []error
	issues = append(issues, listFrontendIssues(m)...)
	issues = append(issues, c.TabKinds.ListIssues()...)
	if !manifest.IsValidCategory(c.Category) {
		issues = append(issues, fmt.Errorf("%w: category %q is not lowercase words joined by hyphens", manifest.ErrInvalidContribution, c.Category))
	}
	if c.Feature != strings.TrimSpace(c.Feature) {
		issues = append(issues, fmt.Errorf("%w: feature %q has surrounding space", manifest.ErrInvalidContribution, c.Feature))
	}
	issues = append(issues, c.Themes.ListIssues()...)
	issues = append(issues, c.Readers.ListIssues()...)
	issues = append(issues, c.Slots.ListIssues()...)
	issues = append(issues, listSlotCommandIssues(c)...)
	issues = append(issues, c.SlotPoints.ListIssues()...)
	issues = append(issues, listSlotSettingIssues(m)...)
	issues = append(issues, listHandlerIssues(m)...)
	issues = append(issues, listTriggerIssues(c)...)
	issues = append(issues, c.TextKinds.ListIssues()...)
	issues = append(issues, listListenerIssues(m)...)
	issues = append(issues, listKeybindingIssues(c)...)
	issues = append(issues, c.ViewCapabilities.ListIssues(m.ID)...)
	issues = append(issues, c.DropHandlers.ListIssues()...)
	issues = append(issues, c.ConnectionTypes.ListIssues()...)
	issues = append(issues, c.Operations.ListIssues()...)
	issues = append(issues, listSearchFunctionIssues(c.SearchFunctions)...)
	issues = append(issues, c.Licenses.ListIssues()...)
	issues = append(issues, c.Editor.ListIssues()...)
	return append(issues, c.FrameOrigins.ListIssues()...)
}

func listFrontendIssues(m manifest.Manifest) []error {
	if m.Frontend.IsDeclared() {
		return nil
	}
	c := m.Contributes
	declared := []struct {
		isDeclared bool
		err        error
	}{
		{len(c.TabKinds) > 0, fmt.Errorf("%w: the plugin declares tab kinds and has no frontend to register them", manifest.ErrInvalidContribution)},
		{c.Slots.HasViews(), fmt.Errorf("%w: the plugin places views in slots and has no frontend to register them", manifest.ErrInvalidContribution)},
		{len(c.Readers) > 0, fmt.Errorf("%w: the plugin declares readers and has no frontend to show them", manifest.ErrInvalidReader)},
		{len(c.ViewCapabilities) > 0, fmt.Errorf("%w: the plugin declares view capabilities and has no frontend to register them", manifest.ErrInvalidContribution)},
		{len(c.DropHandlers) > 0, fmt.Errorf("%w: the plugin declares drop handlers and has no frontend to register them", manifest.ErrInvalidContribution)},
		{len(c.Editor.Extensions) > 0, fmt.Errorf("%w: the plugin declares editor extensions and has no frontend to register them", manifest.ErrInvalidContribution)},
	}
	var issues []error
	for _, one := range declared {
		if one.isDeclared {
			issues = append(issues, one.err)
		}
	}
	return issues
}

func listSlotCommandIssues(c manifest.Contributes) []error {
	var issues []error
	for _, entry := range c.Slots {
		if entry.Command == "" {
			continue
		}
		if !c.Commands.CanRun(entry.Command) {
			issues = append(issues, fmt.Errorf("%w: command %q is neither declared by the manifest nor the full id of a command", manifest.ErrInvalidSlotEntry, entry.Command))
		}
		issues = append(issues, c.Commands.ListValueIssues(entry.Command, entry.Values)...)
	}
	return issues
}

func listSlotSettingIssues(m manifest.Manifest) []error {
	settings := 0
	for _, setting := range m.Settings {
		if setting.Type == manifest.SettingTypeSlots {
			settings++
		}
	}
	points := len(m.Contributes.SlotPoints)
	var issues []error
	if points > 0 && settings == 0 {
		issues = append(issues, fmt.Errorf("%w: the plugin declares slot points and no setting of the type %s to keep them in", manifest.ErrInvalidSlotPoint, manifest.SettingTypeSlots))
	}
	if points == 0 && settings > 0 {
		issues = append(issues, fmt.Errorf("%w: the plugin declares a setting of the type %s and no slot point", manifest.ErrInvalidSlotPoint, manifest.SettingTypeSlots))
	}
	if settings > 1 {
		issues = append(issues, fmt.Errorf("%w: the plugin declares %d settings of the type %s, and keeps its slots in one", manifest.ErrInvalidSlotPoint, settings, manifest.SettingTypeSlots))
	}
	return issues
}

func listHandlerIssues(m manifest.Manifest) []error {
	issues := m.Contributes.Handlers.ListIssues()
	if len(m.Contributes.Handlers) > 0 && !m.Backend.HasEntrypoint() && !m.Frontend.IsDeclared() {
		issues = append(issues, fmt.Errorf("%w: the plugin declares handlers and has no frontend or backend to run them", manifest.ErrInvalidHandler))
	}
	return issues
}

func listTriggerIssues(c manifest.Contributes) []error {
	issues := c.Triggers.ListIssues()
	for _, declared := range c.Triggers {
		_, isHandled := c.Handlers.Get(declared.Command)
		_, isDeclared := c.Commands.Get(declared.Command)
		if !isHandled && !isDeclared {
			issues = append(issues, fmt.Errorf("%w: on %q runs %q, which the plugin does not handle", manifest.ErrInvalidTrigger, declared.Event, declared.Command))
		}
	}
	return issues
}

func listListenerIssues(m manifest.Manifest) []error {
	var issues []error
	listeners := m.Contributes.Listeners
	if len(listeners) > 0 && !m.Backend.HasEntrypoint() {
		issues = append(issues, fmt.Errorf("%w: the plugin declares listeners and has no backend to serve them", manifest.ErrInvalidContribution))
	}
	issues = append(issues, listeners.ListIssues()...)
	for _, declared := range listeners {
		if declared.Port != 0 || declared.PortSetting == "" {
			continue
		}
		if setting, ok := m.Settings.Get(declared.PortSetting); !ok || setting.Type != manifest.SettingTypeNumber {
			issues = append(issues, fmt.Errorf("%w: listener %q has port setting %q, which is not a number setting of the plugin",
				manifest.ErrInvalidContribution, declared.Name, declared.PortSetting))
		}
	}
	return issues
}

func listKeybindingIssues(c manifest.Contributes) []error {
	issues := c.Keybindings.ListIssues()
	for _, entry := range c.Keybindings {
		if !c.Commands.CanRun(entry.Command) {
			issues = append(issues, fmt.Errorf("%w: key %q: command %q is neither declared by the manifest nor the full id of a command",
				manifest.ErrInvalidKeybinding, entry.Key, entry.Command))
			continue
		}
		issues = append(issues, c.Commands.ListValueIssues(entry.Command, entry.Values)...)
	}
	return issues
}

func listSearchFunctionIssues(set searchfunction.Set) []error {
	issues := searchfunction.ListIssues(set)
	for i, issue := range issues {
		issues[i] = fmt.Errorf("%w: %w", manifest.ErrInvalidContribution, issue)
	}
	return issues
}

func listOptionDependencyIssues(m manifest.Manifest) []error {
	var issues []error
	for _, s := range m.Settings {
		for _, options := range m.Settings.ListAllOptions(s) {
			for _, option := range options {
				for _, id := range option.Dependencies {
					if !m.Dependencies.Has(id) {
						issues = append(issues, fmt.Errorf("%w: %s option %q provisions %q, which the manifest does not declare",
							manifest.ErrInvalidSetting, s.Key, option.Value, id))
					}
				}
			}
		}
	}
	return issues
}
