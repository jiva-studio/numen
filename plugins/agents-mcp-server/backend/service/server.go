package service

import (
	"context"

	"github.com/jiva-studio/numen/plugins/agents-mcp-server/backend/internal/adapter/diagnostics"
	"github.com/jiva-studio/numen/plugins/agents-mcp-server/backend/internal/adapter/mcphttp"
	"github.com/jiva-studio/numen/plugins/agents-mcp-server/backend/internal/adapter/mcpserver"
	"github.com/jiva-studio/numen/plugins/agents-mcp-server/backend/usecase/exposetools"
)

// endpoint is the MCP server with its HTTP transport.
type endpoint struct {
	*mcphttp.Server
	mcp   *mcpserver.Server
	tools *exposetools.Aggregator
}

func newEndpoint(token string, client exposetools.Host) *endpoint {
	mcp := mcpserver.New()
	tools := exposetools.NewAggregator(client, mcp, diagnostics.ReportSyncError)
	mcp.Offer(tools)
	tools.Sync(context.Background())
	return &endpoint{Server: mcphttp.New(mcp.GetServer(), token), mcp: mcp, tools: tools}
}
