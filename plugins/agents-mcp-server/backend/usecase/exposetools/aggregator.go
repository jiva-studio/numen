// Package exposetools exposes the tools of the host to MCP clients: it keeps the tools registered on
// an MCP server equal to the host's listing with the instructions it reports, and forwards tool calls
// to the host.
package exposetools

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

// Host lists the tools of the host and calls them.
type Host interface {
	ListTools(ctx context.Context) (tools.ToolList, error)
	InvokeTool(ctx context.Context, call tools.Call) (*tools.CallResponse, error)
}

// Registry holds the tools an MCP server offers. A call of a tool added runs call with the
// arguments of the client.
type Registry interface {
	Add(tool *tools.ToolInfo, call func(ctx context.Context, args []byte) (*tools.CallResponse, error))
	Remove(names ...string)
}

// noHostText is what a call answers when the aggregator has no host to ask.
const noHostText = "no host client configured"

// Aggregator discovers tools from the host and registers them on an MCP server.
type Aggregator struct {
	clientMu   sync.RWMutex
	client     Host
	registry   Registry
	report     func(error)
	mu         sync.RWMutex
	registered map[string]*tools.ToolInfo
	syncMu     sync.Mutex
	sentences  []string
}

// NewAggregator creates an aggregator for the host and the registry. Both may be nil: without a
// host the aggregator registers nothing and refuses calls. A failed sync goes to report.
func NewAggregator(client Host, registry Registry, report func(error)) *Aggregator {
	return &Aggregator{
		clientMu:   sync.RWMutex{},
		client:     client,
		registry:   registry,
		report:     report,
		mu:         sync.RWMutex{},
		syncMu:     sync.Mutex{},
		registered: make(map[string]*tools.ToolInfo),
		sentences:  nil,
	}
}

// HasClient reports whether the aggregator has a host to ask.
func (a *Aggregator) HasClient() bool {
	return a.getClient() != nil
}

// SetClient replaces the host the aggregator asks.
func (a *Aggregator) SetClient(client Host) {
	a.clientMu.Lock()
	defer a.clientMu.Unlock()
	a.client = client
}

func (a *Aggregator) getClient() Host {
	a.clientMu.RLock()
	defer a.clientMu.RUnlock()
	return a.client
}

// GetInstructions returns the distinct instructions of the tools registered at the latest sync, in
// listing order, joined with one space.
func (a *Aggregator) GetInstructions() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return strings.Join(a.sentences, " ")
}

// Sync loads the host tools and reports a failure.
func (a *Aggregator) Sync(ctx context.Context) {
	if err := a.SyncTools(ctx); err != nil {
		a.report(err)
	}
}

// SyncTools queries the host for available tools and updates the registry.
func (a *Aggregator) SyncTools(ctx context.Context) error {
	client := a.getClient()
	if client == nil || a.registry == nil {
		return nil
	}
	a.syncMu.Lock()
	defer a.syncMu.Unlock()

	listing, err := client.ListTools(ctx)
	if err != nil {
		return fmt.Errorf("list host tools: %w", err)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	declared, sentences := readDeclarations(listing)
	a.updateTools(declared)
	a.registered = declared
	a.sentences = sentences
	return nil
}

func readDeclarations(listing tools.ToolList) (map[string]*tools.ToolInfo, []string) {
	declared := make(map[string]*tools.ToolInfo)
	var sentences []string
	for _, wireTool := range listing.Tools {
		if wireTool.GetName() == "" {
			continue
		}
		declared[wireTool.GetName()] = wireTool
		for _, sentence := range wireTool.GetInstructions() {
			if !slices.Contains(sentences, sentence) {
				sentences = append(sentences, sentence)
			}
		}
	}
	return declared, sentences
}

func (a *Aggregator) updateTools(declared map[string]*tools.ToolInfo) {
	for name, tool := range declared {
		if previous, isRegistered := a.registered[name]; isRegistered && isSameTool(previous, tool) {
			continue
		}
		a.registry.Add(tool, func(callCtx context.Context, args []byte) (*tools.CallResponse, error) {
			return a.ExecuteTool(callCtx, name, args)
		})
	}

	var toRemove []string
	for oldName := range a.registered {
		if _, isDeclared := declared[oldName]; !isDeclared {
			toRemove = append(toRemove, oldName)
		}
	}
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_DECREMENT reason="Remove with an empty slice is a no-op"
	if len(toRemove) > 0 {
		a.registry.Remove(toRemove...)
	}
}

// ExecuteTool forwards a tool call to the host and returns its response. The host runs it in the
// vault it has open, without request context: the call does not originate from a Numen request. Without a
// host the response is an error result.
func (a *Aggregator) ExecuteTool(ctx context.Context, name string, args []byte) (*tools.CallResponse, error) {
	client := a.getClient()
	if client == nil {
		return &tools.CallResponse{Result: &tools.CallResult{Text: noHostText, IsError: true}}, nil
	}

	res, err := client.InvokeTool(ctx, tools.Call{
		Name:      name,
		Arguments: args,
		Context:   nil,
		VaultID:   "",
	})
	if err != nil {
		return nil, fmt.Errorf("call host tool %s: %w", name, err)
	}
	return res, nil
}

// isSameTool reports whether two listings of a tool hold the same fields.
func isSameTool(a, b *tools.ToolInfo) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Name == b.Name && a.Title == b.Title && a.Description == b.Description && a.Effect == b.Effect &&
		bytes.Equal(a.InputSchema, b.InputSchema) && bytes.Equal(a.OutputSchema, b.OutputSchema) &&
		slices.Equal(a.Instructions, b.Instructions) && slices.Equal(a.Requires, b.Requires)
}
