package task

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/ports"
)

// conversation is a session of a program and the endpoint that serves it the tools, for the turns of one
// conversation. The first turn of a session is prompted with the distinct instruction sentences of the
// served tools, in the order of the listing, before the attached notes and the prompt. A forced close
// stops the program without ending the session, which also ends a turn that still runs.
type conversation struct {
	mu       sync.Mutex
	session  ports.Session
	served   ServedTools
	isClosed bool

	listed       map[string]*tools.ToolInfo
	instructions string
	isPrompted   bool

	scopeMu     sync.Mutex
	toolContext map[string]string
	vaultID     string
	connection  string
}

func newConversation() *conversation {
	return &conversation{
		mu: sync.Mutex{}, session: nil, served: nil, isClosed: false,
		listed: nil, instructions: "", isPrompted: false,
		scopeMu: sync.Mutex{}, toolContext: nil, vaultID: "", connection: "",
	}
}

func (c *conversation) setTools(listed []*tools.ToolInfo) {
	c.listed = make(map[string]*tools.ToolInfo, len(listed))
	var sentences []string
	for _, one := range listed {
		c.listed[one.GetName()] = one
		for _, sentence := range one.GetInstructions() {
			if !slices.Contains(sentences, sentence) {
				sentences = append(sentences, sentence)
			}
		}
	}
	c.instructions = strings.Join(sentences, " ")
}

func (c *conversation) listNames() []string {
	return slices.Sorted(maps.Keys(c.listed))
}

func (c *conversation) setSession(ctx context.Context, session ports.Session, served ServedTools) error {
	c.mu.Lock()
	isClosed := c.isClosed
	if !isClosed {
		c.session, c.served = session, served
	}
	c.mu.Unlock()
	if isClosed {
		return errors.Join(errClosed, session.Close(ctx), closeServedTools(ctx, served))
	}
	return nil
}

func (c *conversation) setScope(toolContext map[string]string, vaultID, connectionID string) {
	c.scopeMu.Lock()
	defer c.scopeMu.Unlock()
	c.toolContext, c.vaultID, c.connection = maps.Clone(toolContext), vaultID, connectionID
}

func (c *conversation) invokeWith(host Tools) Invoke {
	return func(ctx context.Context, name string, arguments []byte) (*tools.CallResponse, error) {
		c.scopeMu.Lock()
		toolContext, vaultID, connectionID := maps.Clone(c.toolContext), c.vaultID, c.connection
		c.scopeMu.Unlock()
		return host.InvokeTool(ctx, tools.Call{Name: name, Arguments: arguments, Context: toolContext, VaultID: vaultID, ConnectionID: connectionID})
	}
}

func (c *conversation) writePrompt(request *contract.TaskRequest) []string {
	var texts []string
	if !c.isPrompted {
		texts = append(texts, c.instructions)
		if history := contract.GetHistoryPrompt(request); history != "" {
			texts = append(texts, history)
		}
	}
	for _, note := range request.GetContextNotes() {
		texts = append(texts, writeNote(note))
	}
	return append(texts, request.GetPrompt())
}

func writeNote(note *contract.ContextNote) string {
	heading := "The note " + note.GetPath()
	if title := note.GetTitle(); title != "" {
		heading += " (" + title + ")"
	}
	return heading + ":\n\n" + note.GetText()
}

func (c *conversation) close(ctx context.Context, isForced bool) error {
	c.mu.Lock()
	if c.isClosed {
		c.mu.Unlock()
		return nil
	}
	c.isClosed = true
	session, served := c.session, c.served
	c.mu.Unlock()
	var err error
	switch {
	case session == nil:
	case isForced:
		err = session.Stop()
	default:
		err = session.Close(ctx)
	}
	return errors.Join(err, closeServedTools(ctx, served))
}

func closeServedTools(ctx context.Context, served ServedTools) error {
	if served == nil {
		return nil
	}
	return served.Close(context.WithoutCancel(ctx))
}
