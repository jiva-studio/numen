package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chathistory"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/usecase/task"
)

// Mount registers the plugin's services on s, with the tools of the host the process environment
// names. The runs the plugin started end when s closes.
func Mount(s *server.Server) error {
	var listed task.Tools
	var bindings *acp.SessionStore
	if endpoint, err := hostcall.ReadEnv(); err == nil {
		listed = tools.NewClient(endpoint)
		cache := host.NewHost(endpoint).Cache
		bindings = acp.NewSessionStore(func(vaultID string) acp.SessionCache {
			return cache.With(domain.VaultID(vaultID))
		})
	}
	built, err := newAgentServer(parts{tools: listed, bindings: bindings, isAsync: true})
	if err != nil {
		return err
	}
	return mount(s, built)
}

func mount(s *server.Server, a *agentServer) error {
	s.SetUpdateConfig(a.settings.Apply)
	connection.Mount(s, a.Provider())
	host.MountStoreCleanup(s, chathistory.PluginID, a.tasks.ForgetVault)
	s.AddCloser(a.tasks.Close)
	return nil
}
