package plugin

import (
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// PluginStatus describes the enablement and runtime status of a plugin.
type PluginStatus struct {
	ID            string `json:"id"`
	Dir           string `json:"dir,omitempty"`
	Enabled       bool   `json:"enabled"`
	IsActive      bool   `json:"isActive"`
	Failed        bool   `json:"failed"`
	FailureReason string `json:"failureReason,omitempty"`
}

func (r *Registry) GetPluginStatus(pluginID string) (PluginStatus, bool) {
	v, release := r.set.getView()
	defer release()
	if _, ok := v.get(pluginID); !ok {
		return PluginStatus{}, false
	}
	return r.getStatus(v, pluginID), true
}

func (r *Registry) getStatus(v setView, pluginID string) PluginStatus {
	status := PluginStatus{
		ID:            pluginID,
		Enabled:       v.isEnabled(pluginID),
		IsActive:      r.sups.IsActive(pluginID),
		Failed:        false,
		FailureReason: "",
		Dir:           "",
	}
	if sup, ok := r.sups.Get(pluginID); ok {
		if cause := sup.Failure.GetCause(); cause != nil {
			status.Failed = true
			status.FailureReason = cause.Error()
		}
	}
	return status
}

// GetPluginStatuses returns statuses for all registered plugins, in the order of their ids.
func (r *Registry) GetPluginStatuses() []PluginStatus {
	v, release := r.set.getView()
	defer release()
	ordered := v.ordered()
	statuses := make([]PluginStatus, 0, len(ordered)+len(v.listProblems()))
	for _, p := range ordered {
		statuses = append(statuses, r.getStatus(v, p.Manifest.ID))
	}
	for _, problem := range v.listProblems() {
		statuses = append(statuses, PluginStatus{
			ID:            "",
			Dir:           problem.Dir,
			Enabled:       false,
			IsActive:      false,
			Failed:        true,
			FailureReason: problem.Err.Error(),
		})
	}
	return statuses
}

// GetPluginInfos returns specifications of all registered plugins and their settings schemas, in
// the order of their ids.
func (r *Registry) GetPluginInfos() []plugindomain.Info {
	v, release := r.set.getView()
	defer release()
	return r.listInfos(v, v.getSettings)
}

// GetPluginInfosAt returns the plugins as GetPluginInfos does, with the values in force of their settings resolved
// from stored, the values of each plugin by id and setting key, in place of the values the host applied so far.
func (r *Registry) GetPluginInfosAt(stored map[string]map[string]any) []plugindomain.Info {
	v, release := r.set.getView()
	defer release()
	return r.listInfos(v, func(pluginID string) map[string]any { return v.resolveSettings(pluginID, stored[pluginID]) })
}

func (r *Registry) listInfos(v setView, getSettings func(pluginID string) map[string]any) []plugindomain.Info {
	enabled := v.enabled()
	ordered := v.ordered()
	result := make([]plugindomain.Info, 0, len(ordered))
	for _, p := range ordered {
		result = append(result, plugindomain.Info{
			ID:             p.Manifest.ID,
			Name:           p.Manifest.Name,
			Version:        p.Manifest.Version,
			Description:    p.Manifest.Description,
			Capabilities:   p.Manifest.Capabilities,
			Settings:       listSettings(p.Manifest, getSettings(p.Manifest.ID)),
			IsActive:       r.sups.IsActive(p.Manifest.ID),
			Permissions:    p.Manifest.Permissions,
			HasFrontend:    p.Manifest.Frontend.IsDeclared(),
			HasBackend:     p.Manifest.Backend.HasEntrypoint(),
			Readers:        r.readers.ListReaderInfos(enabled, p.Manifest),
			SettingsViews:  slices.Clone(p.Manifest.SettingsViews),
			SettingsTabs:   slices.Clone(p.Manifest.SettingsTabs),
			SettingGroups:  slices.Clone(p.Manifest.SettingGroups),
			Contributions:  r.listContributions(p.Manifest),
			IsOffByDefault: p.Manifest.IsOffByDefault,
			Compute:        p.Manifest.Compute,
		})
	}
	return result
}

func (r *Registry) listContributions(m manifest.Manifest) []plugindomain.Contribution {
	declared := plugindomain.ListContributions(m)
	if r.getTools == nil {
		return declared
	}
	listed := r.getTools(m.ID)
	if len(listed) == 0 {
		return declared
	}
	return append(declared, plugindomain.Contribution{Kind: plugindomain.ContributionTools, Items: listed})
}
