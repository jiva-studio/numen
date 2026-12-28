package settings

import (
	"context"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// ApplyToPlugins gives the plugin host the settings, lets it save the settings a plugin changes
// itself, and has it follow every later change.
type ApplyToPlugins struct {
	codec     ValueCodec
	config    PluginConfig
	write     settingsWriter
	notify    pluginNotifier
	subscribe ChangeSubscriber
	hosts     hostSubscriber
	key       *HostKey
}

// ApplyToPluginsDeps is what ApplyToPlugins is made of. Key identifies the host; it is nil where the host is
// subscribed on every call.
// Subscribe is nil where the changes are not followed.
type ApplyToPluginsDeps struct {
	Codec     ValueCodec
	Config    PluginConfig
	Write     settingsWriter
	Notify    pluginNotifier
	Subscribe ChangeSubscriber
	Hosts     hostSubscriber
	Key       *HostKey
}

// NewApplyToPlugins makes the use case.
func NewApplyToPlugins(deps ApplyToPluginsDeps) *ApplyToPlugins {
	hosts := deps.Hosts
	if deps.Subscribe == nil {
		hosts = ignoredSubscriptions{}
	}
	return &ApplyToPlugins{
		codec: deps.Codec, config: deps.Config, write: deps.Write, notify: deps.Notify,
		subscribe: deps.Subscribe, hosts: hosts, key: deps.Key,
	}
}

// Execute applies the settings of the plugins, the performance limits and the chosen providers to the host, and
// subscribes the host to the setting changes once. ctx lasts as long as the host follows the changes.
func (u *ApplyToPlugins) Execute(ctx context.Context, plugins map[string]map[string]any, performance plugindomain.Performance, providers settingsdomain.ProviderSettings) {
	u.config.SetPerformance(ctx, performance)
	u.config.SetProviderSettings(ctx, providers)
	if plugins != nil {
		u.config.SetSettings(plugins)
	}
	u.config.SetPersistHandler(u.persist)
	u.hosts.Subscribe(ctx, u.key, u.subscribe, u.notify.Execute)
}

func (u *ApplyToPlugins) persist(pluginID, key string, value any) error {
	raw, err := u.codec.Encode(value)
	if err != nil {
		return err
	}
	return u.write.Execute([]settingsdomain.Setting{{Path: []string{pluginID, key}, JSON: raw}})
}

// settingsWriter saves settings.
type settingsWriter interface {
	Execute(entries []settingsdomain.Setting) error
}

// pluginNotifier delivers a batch of setting changes to the plugins that watch them.
type pluginNotifier interface {
	Execute(ctx context.Context, batch []settingsdomain.Setting)
}

// hostSubscriber delivers the setting changes to a host once.
type hostSubscriber interface {
	Subscribe(ctx context.Context, host *HostKey, subscribe ChangeSubscriber, deliver func(context.Context, []settingsdomain.Setting))
}

// ignoredSubscriptions follows no setting changes.
type ignoredSubscriptions struct{}

func (ignoredSubscriptions) Subscribe(context.Context, *HostKey, ChangeSubscriber, func(context.Context, []settingsdomain.Setting)) {
}
