package plugin_test

import (
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func setPlugin(management *plugin.Management, id string, p manifest.DiscoveredPlugin) {
	plugin.SetPlugin(management.Registry, id, p)
}

func getRawPlugin(management *plugin.Management, id string) manifest.DiscoveredPlugin {
	return plugin.GetRawPlugin(management.Registry, id)
}

func supervisorOf(management *plugin.Management, id string) *lifecycle.Supervisor {
	sup, _ := plugin.GetSupervisors(management.Registry).Get(id)
	return sup
}

func putSupervisor(management *plugin.Management, id string, sup *lifecycle.Supervisor) {
	plugin.GetSupervisors(management.Registry).Put(id, sup)
}

func endpointOf(management *plugin.Management, id string) transport.Endpoint {
	endpoint, _ := plugin.GetSupervisors(management.Registry).GetEndpoint(id)
	return endpoint
}

func putEndpoint(management *plugin.Management, id string, endpoint transport.Endpoint) {
	plugin.GetSupervisors(management.Registry).SetEndpoint(id, endpoint)
}

func dropEndpoint(management *plugin.Management, id string) {
	plugin.GetSupervisors(management.Registry).Drop(id)
}
