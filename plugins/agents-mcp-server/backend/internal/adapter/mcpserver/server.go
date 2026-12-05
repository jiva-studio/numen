// Package mcpserver is the MCP server that offers the tools of the host to MCP clients: it declares
// the tools on the MCP SDK server, translates their calls and results, and sends the instructions of
// the tools in the initialize result.
package mcpserver

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-mcp-server/backend/instructions"
)

// Source keeps the tools of the host loaded and holds their instructions.
type Source interface {
	Sync(ctx context.Context)
	GetInstructions() string
}

// Server is the MCP server with the host tools registered on it.
type Server struct {
	mcp *sdk.Server
}

// New creates an MCP server that offers no tool.
func New() *Server {
	return &Server{mcp: sdk.NewServer(
		&sdk.Implementation{
			Name:        "numen",
			Title:       "Numen MCP Server",
			Description: "Exposes Numén tools to external MCP clients",
			Version:     "1.0.0",
			WebsiteURL:  "",
			Icons:       nil,
		},
		newServerOptions(),
	)}
}

func (s *Server) GetServer() *sdk.Server { return s.mcp }

// Add offers a tool. A call of it runs call with the arguments the client sent. The input schema is always
// an object schema; the output schema is declared only when the host lists an object schema. A host
// error code becomes an error result.
func (s *Server) Add(tool *tools.ToolInfo, call func(ctx context.Context, args []byte) (*tools.CallResponse, error)) {
	s.mcp.AddTool(newTool(tool), func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		var args []byte
		if req.Params != nil {
			args = req.Params.Arguments
		}
		res, err := call(ctx, args)
		if err != nil {
			return nil, err
		}
		return newResult(tool.GetName(), res), nil
	})
}

// Remove stops offering the tools.
func (s *Server) Remove(names ...string) { s.mcp.RemoveTools(names...) }

// Offer loads the tools of the source before a client lists them or initializes, and adds their
// instructions to the initialize result.
func (s *Server) Offer(source Source) {
	s.mcp.AddReceivingMiddleware(newSyncMiddleware(source))
}

func newSyncMiddleware(source Source) sdk.Middleware {
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			switch method {
			case "tools/list":
				source.Sync(ctx)
			case "initialize", "server/discover":
				source.Sync(ctx)
				result, err := next(ctx, method, req)
				if err == nil {
					writeInstructions(result, instructions.Join(source.GetInstructions()))
				}
				return result, err
			}
			return next(ctx, method, req)
		}
	}
}

func writeInstructions(result sdk.Result, text string) {
	switch res := result.(type) {
	case *sdk.InitializeResult:
		if res != nil {
			res.Instructions = text
		}
	case *sdk.DiscoverResult:
		if res != nil {
			res.Instructions = text
		}
	}
}

func newServerOptions() *sdk.ServerOptions {
	opts := new(sdk.ServerOptions)
	opts.Instructions = instructions.Server
	return opts
}
