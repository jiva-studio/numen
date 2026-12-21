package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginmanifest"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audiosession"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/absent"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/providerbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	settingsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

func newAbsentExecution(reason plugindomain.UnavailableReason, cause error) *PluginExecution {
	runtime := absent.Runtime{Reason: reason, Cause: cause}
	settings := absent.Settings{}
	return &PluginExecution{
		Runtime: pluginRuntime{
			Starter: runtime, pluginRetrier: runtime, Listing: absent.PluginLister{}, Resolver: runtime,
			Manifests: pluginmanifest.Open(runtime, runtime, runtime), pluginEventEmitter: absent.Events{}, pluginBinding: runtime,
			PluginFailures: runtime, ConfigWatcher: runtime, ClientLookup: transport.NewClientLookup(nil),
		},
		Watch: PluginWatch{
			pluginLifecycle: settings, dependencyReporter: settings, ContentTypeTable: contenttype.Open(), stopBackground: providerbridge.NewBackground().Stop,
		},
		Health:    plugin.NewHealthList(),
		Processes: absent.Processes{},
	}
}

func newAbsentPreferences() *PluginPreferences {
	settings := absent.Settings{}
	return &PluginPreferences{
		configuration: pluginConfiguration{
			pluginSettingDeclarer: settings, configRefresher: settings, PluginConfig: settings,
			PluginSettings: settings,
		},
		ApplySetting: func(context.Context, string, string, any) error { return nil },
		views:        pluginViews{Follow: func(settingsusecase.ChangeSubscriber) settingsusecase.ChangeSubscriber { return nil }},
		SetStorage:   func(string, string) {},
		SetRunMode:   func(string) {},
	}
}

func newAbsentEndpoints() *PluginEndpoints {
	return &PluginEndpoints{lender: hostendpoint.NewLender(), audio: audiosession.New()}
}
