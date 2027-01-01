package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/internal/adapter/executable"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/internal/adapter/mcpendpoint"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/internal/adapter/process"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/internal/adapter/sessionstore"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/internal/adapter/tempdir"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/internal/adapter/toolarguments"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/internal/adapter/toolconfig"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/usecase/completion"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/usecase/runs"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/usecase/task"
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
	bindings    *acp.SessionStore
	environment ports.Environment
	tools       task.Tools
}

func newAgent(p parts) (*agent, error) {
	values := new(hostsettings.Store)
	lister := process.Lister{}
	models, err := catalog.New(lister, lister.ReportError)
	if err != nil {
		return nil, err
	}
	tasks, err := task.New(task.Dependencies{
		Bindings: p.bindings,
		Settings: values, Finder: executable.Finder{}, Reasoning: models, Launcher: process.Launcher{},
		ToolConfig: toolconfig.Files{}, Environment: p.environment, Tools: p.tools, ToolServer: mcpendpoint.Server{}, Arguments: toolarguments.Codec{},
		Runs: runs.New(tempdir.Folders{Pattern: "numen-claude-*"}), Sessions: sessionstore.New(),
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
