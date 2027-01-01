package service

import (
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/acpclient"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/logging"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/mcpendpoint"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/process"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/internal/adapter/toolarguments"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/usecase/completion"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/usecase/detection"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/usecase/listing"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/usecase/task"
)

// machine is what the plugin reaches on the machine and on the host. Tools is nil where the plugin has
// no host to list the tools on.
type machine struct {
	lookPath func(string) (string, error)
	launcher process.Launcher
	timer    clock.System
	tools    task.Tools
	clock    cache.Clock
	bindings *contract.SessionStore
}

type agentServer struct {
	settings   *hostsettings.Store
	completion *completion.Completion
	tasks      *task.Runner
	detection  *detection.Detection
}

func newAgentServer(on machine) (*agentServer, error) {
	values := new(hostsettings.Store)
	client := acpclient.NewClient(on.launcher, on.timer)
	lister, listErr := listing.New(client, on.clock)
	answers, compErr := completion.New(completion.Dependencies{Settings: values, Sessions: client, Listings: lister, LookPath: on.lookPath})
	tasks, taskErr := task.New(task.Dependencies{
		Sessions: client, LookPath: on.lookPath, Tools: on.tools, ToolServer: mcpendpoint.Server{}, Arguments: toolarguments.Codec{},
		Clock: on.clock, Settings: values, Log: logging.Log{}, Bindings: on.bindings,
	})
	if err := errors.Join(listErr, compErr, taskErr); err != nil {
		return nil, err
	}
	return &agentServer{settings: values, completion: answers, tasks: tasks, detection: detection.New(on.lookPath)}, nil
}
