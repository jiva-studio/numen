package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/internal/adapter/antigravity"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/internal/adapter/mcpendpoint"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/internal/adapter/process"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/internal/adapter/toolarguments"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/usecase/completion"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/usecase/runs"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/usecase/task"
)

// agent holds the use cases of the plugin.
type agent struct {
	settings   *hostsettings.Store
	tasks      *task.Runner
	completion *completion.Completion
}

// parts are what differs between the plugin process, a host that links the plugin in, and a test.
// Tools is nil where the plugin has no host to list the tools on.
type parts struct {
	bindings *acp.SessionStore
	tools    task.Tools
}

func newAgent(p parts) (*agent, error) {
	values := new(hostsettings.Store)
	cli := antigravity.New(process.Supervisor{})
	models := catalog.New(cli)
	tasks, err := task.New(task.Dependencies{
		Bindings: p.bindings,
		Settings: values, Program: cli, Models: models, Launcher: process.Launcher{},
		Tools: p.tools, ToolServer: mcpendpoint.Server{}, Arguments: toolarguments.Codec{}, Runs: runs.New(),
	})
	if err != nil {
		return nil, err
	}
	answers, err := completion.New(completion.Dependencies{Settings: values, Answerer: tasks, Models: models})
	if err != nil {
		return nil, err
	}
	return &agent{settings: values, tasks: tasks, completion: answers}, nil
}
