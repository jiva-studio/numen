package plugin

import (
	"maps"
	"slices"
	"time"
)

// ProcessDetail is one line a plugin reports about its process: a label, which is a key of the locale files of the
// plugin, and its value, which is finished text.
type ProcessDetail struct {
	Label string
	Value string
}

// Process is the process of a plugin that runs. LastUseTime is when a lease was last taken or
// returned. IdleStopTime is from when the core stops the process for idleness, and zero while it
// holds a lease or runs inside the core.
type Process struct {
	PluginID     string
	StartTime    time.Time
	LastUseTime  time.Time
	LeaseCount   int
	IsInProcess  bool
	IdleStopTime time.Time
	Details      []ProcessDetail
	StartedBy    Holder
	Holders      []Holder
}

// ProcessStatus is a process that runs, with the name of its plugin and the worst health item of the
// plugin. Health is HealthOK where the plugin has no item.
type ProcessStatus struct {
	Process
	PluginName string
	Health     HealthSeverity
	HealthText string
	Params     map[string]string
}

// GetWorstHealth returns the item of the plugin with the highest severity, the first reported among
// equals, and false where the plugin has none.
func GetWorstHealth(items []HealthItem, pluginID string) (HealthItem, bool) {
	var worst HealthItem
	isFound := false
	for _, item := range items {
		if item.PluginID != pluginID || item.Severity <= HealthOK {
			continue
		}
		if !isFound || item.Severity > worst.Severity {
			worst, isFound = item, true
		}
	}
	return worst, isFound
}

// ProcessList is the processes that run, in the order of the plugin ids, as they were at Time.
type ProcessList struct {
	Time      time.Time
	Processes []ProcessStatus
}

// IsSameProcess reports whether two processes say the same.
func IsSameProcess(a, b Process) bool {
	return a.PluginID == b.PluginID && a.StartTime == b.StartTime && a.LastUseTime == b.LastUseTime &&
		a.LeaseCount == b.LeaseCount && a.IsInProcess == b.IsInProcess && a.IdleStopTime == b.IdleStopTime &&
		IsSameHolder(a.StartedBy, b.StartedBy) && slices.EqualFunc(a.Holders, b.Holders, IsSameHolder) && slices.Equal(a.Details, b.Details)
}

// IsSameStatus reports whether two statuses say the same.
func IsSameStatus(a, b ProcessStatus) bool {
	return IsSameProcess(a.Process, b.Process) &&
		a.PluginName == b.PluginName && a.Health == b.Health && a.HealthText == b.HealthText &&
		maps.Equal(a.Params, b.Params)
}

// ConditionIdentityWork holds while an identity restore, device link, or device revocation waits for a plugin.
// The host keeps a persistent backend that requires the identity while this condition holds.
const ConditionIdentityWork = "identity-work"
