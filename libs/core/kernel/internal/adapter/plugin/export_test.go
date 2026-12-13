package plugin

import (
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/delivery"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/portproxy"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

const SettingEnabled = settingEnabled

var (
	ErrBuiltInRegistered = errBuiltInRegistered
	ErrHostClosed        = errHostClosed
	ErrListenerPortValue = errListenerPortValue
	ErrNotAFile          = errNotAFile
	ErrNotAccepted       = errNotAccepted
	ErrNotForTarget      = errNotForTarget
	ErrPathNotFound      = errPathNotFound
	ErrPluginNotFound    = errPluginNotFound
	ErrProviderIDTaken   = errProviderIDTaken
)

// SetPlugin stores p in the set of the registry as it is, without the checks of a scan.
func SetPlugin(r *Registry, id string, p manifest.DiscoveredPlugin) {
	r.set.mu.Lock()
	defer r.set.mu.Unlock()
	r.set.plugins[id] = p
}

// GetRawPlugin returns the plugin of the set whether or not it is enabled.
func GetRawPlugin(r *Registry, id string) manifest.DiscoveredPlugin {
	p, _ := r.set.getKnownPlugin(id)
	return p
}

// AddProblem records a problem of a scan in the set of the registry.
func AddProblem(r *Registry, problem manifestjson.DiscoveryProblem) {
	r.set.mu.Lock()
	r.set.problems = append(r.set.problems, problem)
	r.set.mu.Unlock()
}

// GetName returns the name the set gives the plugin.
func GetName(r *Registry, id string) string { return r.set.getName(id) }

// GetRequirementIDs returns the ids of the requirements the plugin declares.
func GetRequirementIDs(r *Registry, id string) []string { return r.set.getRequirementIDs(id) }

// GetLaunch returns how the set launches p.
func GetLaunch(r *Registry, p manifest.DiscoveredPlugin) supervision.Launch {
	return r.set.getLaunch(p)
}

func GetSupervisors(r *Registry) *supervision.Supervisors { return r.sups }

// SetPerformance sets the performance limits the push holds, without pushing them.
func SetPerformance(c *ConfigPush, performance plugindomain.Performance) { c.performance = performance }

func GetDelivery(c *ConfigPush) *delivery.Delivery { return c.delivery }

// HoldScan holds the gate against the start of a plugin, as a scan of the folders does.
func HoldScan(d *Discovery) { d.scan.holdScan() }

// ReleaseScan releases the hold HoldScan took.
func ReleaseScan(d *Discovery) { d.scan.releaseScan() }

func GetStopper(t *Teardown) *supervision.Stopper { return t.stopper }

// CreateTarget returns the target the listener name of the plugin forwards its connections to.
func CreateTarget(l *Listeners, pluginID, name string) portproxy.Target {
	return l.createTarget(pluginID, name)
}

// ListSettings lists the settings of a manifest as a window draws them.
func ListSettings(declared manifest.Manifest, values map[string]any) []plugindomain.Setting {
	return listSettings(declared, values)
}

// FormatSettingValues formats values as the text a plugin is configured with.
func FormatSettingValues(values map[string]any) map[string]string {
	return formatSettingValues(values)
}

// WaitKeeperIdle returns once no start, restart or refresh of the keeper runs. A restart counts from the exit it
// follows, which the supervisor reports before it goes dormant.
func WaitKeeperIdle(k *Keeper) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for k.work.count > 0 {
		k.work.idle.Wait()
	}
}

// CountStartWaiters returns how many callers wait for the starts of plugin processes that run.
func CountStartWaiters(a *Activation) int {
	a.starts.mu.Lock()
	defer a.starts.mu.Unlock()
	waiters := 0
	for _, start := range a.starts.starts {
		waiters += start.waiters
	}
	return waiters
}
