package service

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chathistory"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/process"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/ticker"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/usecase/task"
)

// idleCheck is how often the sessions that have gone unused are looked for.
const idleCheck = time.Minute

// Mount registers the plugin's services on s, with the tools of the host the process environment names.
func Mount(s *server.Server) error {
	var listed task.Tools
	var bindings *contract.SessionStore
	if endpoint, err := hostcall.ReadEnv(); err == nil {
		listed = tools.NewClient(endpoint)
		cache := host.NewHost(endpoint).Cache
		bindings = contract.NewSessionStore(func(vaultID string) contract.SessionCache {
			return cache.With(domain.VaultID(vaultID))
		})
	}
	return mountMachine(s, machine{
		lookPath: process.LookPath, launcher: process.Launcher{}, timer: clock.System{}, tools: listed, clock: clock.System{}, bindings: bindings,
	})
}

func mountMachine(s *server.Server, on machine) error {
	agent, err := newAgentServer(on)
	if err != nil {
		return err
	}
	return mount(s, agent)
}

func mount(s *server.Server, agent *agentServer) error {
	s.SetUpdateConfig(agent.settings.Apply)
	connection.Mount(s, agent.Provider())
	host.MountStoreCleanup(s, chathistory.PluginID, agent.tasks.ForgetVault)
	stopChecks := ticker.Start(idleCheck, func() error { return agent.tasks.CloseIdle(context.Background()) })
	s.AddCloser(func() error {
		return errors.Join(stopChecks(), agent.tasks.Close(context.Background()))
	})
	return nil
}
