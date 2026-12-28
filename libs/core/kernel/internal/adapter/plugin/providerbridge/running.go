package providerbridge

import (
	"context"
	"sync"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
)

// RunningHost hands out a plugin whose process runs, with a question lease on it, without starting it.
type RunningHost interface {
	AcquireRunningForQuestion(pluginID string, holder plugin.Holder) (transport.Endpoint, bool)
	ReleaseQuestion(pluginID, token string, holder plugin.Holder)
}

// RunningSource opens the provider of a plugin only while its process runs, for a question the core asks
// it for itself, and runs the refreshes that ask them in the background.
type RunningSource struct {
	host       RunningHost
	clients    transport.ClientSource
	background *Background
}

// NewRunningSource returns the source over the running plugins of host, which reaches each through the
// client clients keeps for its endpoint, and runs its refreshes in background.
func NewRunningSource(host RunningHost, clients transport.ClientSource, background *Background) *RunningSource {
	return &RunningSource{host: host, clients: clients, background: background}
}

// RunRefresh runs work on a goroutine of the background work of the host, within RefreshLimit.
func (s *RunningSource) RunRefresh(work func(ctx context.Context)) {
	s.background.RunRefresh(work)
}

// OpenRunningProvider returns the provider of the plugin with the function that releases the plugin, and
// false where the process of the plugin does not run. The plugin is never started.
func (s *RunningSource) OpenRunningProvider(ctx context.Context, pluginID string) (connectionport.Provider, func(), bool) {
	holder := plugin.GetHolder(ctx, plugin.Purpose{Text: "lease.callProvider"})
	endpoint, isRunning := s.host.AcquireRunningForQuestion(pluginID, holder)
	if !isRunning {
		return nil, nil, false
	}
	interceptor := connect.WithInterceptors(transport.CreateAuthInterceptor(endpoint.Token))
	client := numenv1connect.NewProviderServiceClient(s.clients.GetClient(endpoint), transport.GetBaseURL(endpoint), interceptor)
	var once sync.Once
	return &provider{client: client}, func() { once.Do(func() { s.host.ReleaseQuestion(pluginID, endpoint.Token, holder) }) }, true
}
