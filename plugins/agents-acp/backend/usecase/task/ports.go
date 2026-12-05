package task

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
)

// Launcher starts the agent program of a session.
type Launcher = acp.Launcher

// Timer waits for the time a session allows an agent.
type Timer = acp.Timer

// Tools lists the tools of the host the plugin may offer and runs a call of one.
type Tools interface {
	ListTools(ctx context.Context) (tools.ToolList, error)
	InvokeTool(ctx context.Context, call tools.Call) (*tools.CallResponse, error)
}

// Invoke runs one call of a served tool with the JSON arguments of the agent.
type Invoke func(ctx context.Context, name string, arguments []byte) (*tools.CallResponse, error)

// ToolServer serves tools to an agent program.
type ToolServer interface {
	Serve(ctx context.Context, listed []*tools.ToolInfo, invoke Invoke) (ServedTools, error)
}

// ServedTools is where tools are served, the token presented there, and how the serving ends.
type ServedTools interface {
	GetURL() string
	GetToken() string
	Close(ctx context.Context) error
}

// Clock tells the time a session was last used.
type Clock interface {
	Now() time.Time
}

// Settings gives the limit of a request of a connection; zero is the default.
type Settings interface {
	RequestTimeout() time.Duration
}

// Arguments reads the JSON arguments of a tool call.
type Arguments interface {
	// ReadSubject returns what the call is about and the path it works on; both are empty where the arguments say neither.
	ReadSubject(arguments []byte) (about, path string)
}
