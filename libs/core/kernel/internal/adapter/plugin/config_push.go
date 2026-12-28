package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/delivery"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/process"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
)

// configPlugins is what the push reads of the set of plugins.
type configPlugins interface {
	getKnownPlugin(pluginID string) (manifest.DiscoveredPlugin, bool)
	listIDs() []string
	getPluginSettings(pluginID string) map[string]any
}

// ConfigPush gives the running plugins their configuration: the settings, the performance profile and the
// chosen providers, each time one of them changes.
type ConfigPush struct {
	set      configPlugins
	sups     *supervision.Supervisors
	report   func(error)
	health   pluginport.HealthSink
	delivery *delivery.Delivery
	build    string
	profile  delivery.Profile
}

// ConfigPushDeps are what a ConfigPush reads, where it reports an error and the list it keeps the
// refusals of the plugins in, as the item plugin.HealthKeyConfigure of each plugin. Build names the build of the
// application, empty where it names none.
type ConfigPushDeps struct {
	Set         *PluginSet
	Supervisors *supervision.Supervisors
	Report      func(error)
	Health      pluginport.HealthSink
	Build       string
}

func NewConfigPush(d ConfigPushDeps) *ConfigPush {
	c := &ConfigPush{set: d.Set, sups: d.Supervisors, report: d.Report, health: d.Health, build: d.Build}
	c.delivery = delivery.New(c)
	return c
}

// ListPluginIDs returns the ids of the plugins the host knows.
func (c *ConfigPush) ListPluginIDs() []string {
	return c.set.listIDs()
}

// GetClient returns the client that calls the plugin process an endpoint belongs to.
func (c *ConfigPush) GetClient(endpoint transport.Endpoint) *http.Client {
	return transport.NewClientLookup(c.sups.Clients()).GetClient(endpoint)
}

// Refresh sends Configure to each running plugin that was not given its configuration yet, and to
// each plugin in forced, and waits for every send. An edit of a connection calls it after the change
// is committed. The error names each plugin whose send failed.
// If ctx ends or the call times out the plugin stays due; if the plugin answered with an error a plain refresh does not resend.
func (c *ConfigPush) Refresh(ctx context.Context, forced ...string) error {
	return c.delivery.Refresh(ctx, forced)
}

// WatchPluginConfig registers fn to run each time the plugin has been given its configuration, and each
// time its configuration changes while it does not run, as when it is switched on or off. A started plugin
// given the configuration fn last ran for does not run fn.
// fn runs on its own goroutine, so it may call the plugin while the delivery of Configure is locked.
// The returned function removes the registration.
func (c *ConfigPush) WatchPluginConfig(pluginID string, fn func()) (stop func()) {
	return c.delivery.WatchConfig(pluginID, fn)
}

// GetPluginConfigRevision returns a digest of what the plugin is configured with: the version of its code, its settings
// without the enabled flag, the performance limits and the chosen providers it is given. Equal revisions are one
// configuration, in this process or another.
func (c *ConfigPush) GetPluginConfigRevision(pluginID string) string {
	settings := maps.Clone(c.set.getPluginSettings(pluginID))
	delete(settings, settingEnabled)
	discovered, _ := c.set.getKnownPlugin(pluginID)
	return c.profile.GetRevision(c.GetCodeVersion(pluginID), settings, discovered.Manifest)
}

// GetCodeVersion returns the version of the code the plugin runs: its manifest version, with the build of the
// application as semver build metadata where it names one. A built-in manifest keeps 0.0.0 from one build to the next,
// so what the host keeps of the answers of a plugin under this version is asked again after an update.
func (c *ConfigPush) GetCodeVersion(pluginID string) string {
	discovered, _ := c.set.getKnownPlugin(pluginID)
	if c.build == "" {
		return discovered.Manifest.Version
	}
	return discovered.Manifest.Version + "+" + c.build
}

// NotifyPluginConfig sends the resolved configuration to a running plugin process.
func (c *ConfigPush) NotifyPluginConfig(ctx context.Context, pluginID string) error {
	if err := c.delivery.Lock(ctx); err != nil {
		return err
	}
	defer c.delivery.Unlock()
	return c.configurePlugin(ctx, pluginID)
}

func (c *ConfigPush) configurePlugin(ctx context.Context, pluginID string) error {
	if sup, ok := c.sups.Get(pluginID); ok {
		if err := sup.Child.SetNice(c.GetProcessNice()); err != nil && !errors.Is(err, process.ErrNiceDenied) {
			c.report(fmt.Errorf("set priority of %s: %w", pluginID, err))
		}
	}
	return c.delivery.Configure(ctx, pluginID)
}

// SetPerformance records the limits of the performance profile and pushes them to every
// running plugin when they changed. A plugin that is not running receives them with its first
// Configure call.
func (c *ConfigPush) SetPerformance(ctx context.Context, performance plugindomain.Performance) {
	if !c.profile.SetPerformance(performance) {
		return
	}
	for _, id := range c.sups.ListEndpointOwners() {
		if err := c.NotifyPluginConfig(ctx, id); err != nil {
			c.report(fmt.Errorf("push the performance limits to plugin %s: %w", id, err))
		}
	}
}

// SetProviderSettings records the providers the person chose and pushes them to every running plugin whose values
// changed.
func (c *ConfigPush) SetProviderSettings(ctx context.Context, providers settingsdomain.ProviderSettings) {
	isAffected := c.profile.SetProviders(providers)
	for _, id := range c.sups.ListEndpointOwners() {
		discovered, _ := c.set.getKnownPlugin(id)
		if !isAffected(discovered.Manifest) {
			continue
		}
		if err := c.NotifyPluginConfig(ctx, id); err != nil {
			c.report(fmt.Errorf("push the chosen providers to plugin %s: %w", id, err))
		}
	}
}

// GetProcessNice returns the configured niceness for a newly launched plugin.
func (c *ConfigPush) GetProcessNice() int {
	profile := c.profile.GetPerformance(nil)
	if profile.Profile == "" {
		return machine.ResolveCompute(machine.ProfileBalanced, machine.Specs{}).Nice
	}
	return profile.Nice
}

func (c *ConfigPush) awaitFirstConfigure(pluginID string) {
	c.delivery.AwaitFirstConfigure(pluginID)
}

func (c *ConfigPush) waitFirstConfigure(ctx context.Context, pluginID string) error {
	return c.delivery.WaitFirstConfigure(ctx, pluginID)
}

func (c *ConfigPush) clearFirstConfigure(pluginID string) {
	c.delivery.ClearFirstConfigure(pluginID)
}

func (c *ConfigPush) configureActivated(ctx context.Context, pluginID string) error {
	if lockErr := c.delivery.Lock(ctx); lockErr != nil {
		return lockErr
	}
	configureErr := c.configurePlugin(ctx, pluginID)
	c.delivery.ClearFirstConfigure(pluginID)
	c.delivery.Unlock()
	// A refusal of the plugin is listed as its configure item.
	if refused, _ := errors.AsType[*delivery.RefusedError](configureErr); configureErr != nil && refused == nil {
		c.report(fmt.Errorf("push settings to plugin %s: %w", pluginID, configureErr))
	}
	return nil
}

// RecordConfigureAnswer lists the refusal of a Configure call as the configure item of the plugin, with
// the text of the refusal as its text, and takes the item out once a call is answered without one.
func (c *ConfigPush) RecordConfigureAnswer(pluginID string, refused *delivery.RefusedError) {
	if refused == nil {
		c.health.Remove(pluginID, plugindomain.HealthKeyConfigure)
		return
	}
	text, detail := plugindomain.FitHealthText(refused.Text)
	c.health.Set(plugindomain.HealthItem{
		PluginID: pluginID,
		Key:      plugindomain.HealthKeyConfigure,
		Severity: plugindomain.HealthError,
		Text:     text,
		Detail:   detail,
		Params:   refused.Params,
		Action: &plugindomain.HealthAction{
			Command: plugindomain.AppCommandOpenSettings,
			Values:  map[string]string{plugindomain.OpenSettingsPlugin: pluginID},
		},
	})
}

func (c *ConfigPush) GetSnapshot(pluginID string) (delivery.Snapshot, bool, error) {
	discovered, _ := c.set.getKnownPlugin(pluginID)
	performance := c.profile.GetPerformance(discovered.Manifest.Compute)
	endpoint, hasEndpoint := c.sups.GetEndpoint(pluginID)
	sup, hasSup := c.sups.Get(pluginID)
	if !hasEndpoint || !hasSup {
		return delivery.Snapshot{}, false, nil
	}
	if state := sup.GetState(); state != lifecycle.StateActive && state != lifecycle.StateIdle {
		return delivery.Snapshot{}, false, nil
	}
	rawSettings := c.set.getPluginSettings(pluginID)
	values := formatSettingValues(rawSettings)
	maps.Copy(values, performance.GetConfigValues())
	maps.Copy(values, formatSettingValues(c.profile.GetProviderValues(discovered.Manifest)))
	return delivery.Snapshot{
		PluginID: pluginID,
		Endpoint: endpoint,
		Values:   values,
	}, true, nil
}
