package acp

import (
	"encoding/json"
	"strings"
)

// StopReason is why the program ended a turn, as the protocol names it.
type StopReason string

// The stop reasons of the protocol.
const (
	StopEndTurn         StopReason = "end_turn"
	StopMaxTokens       StopReason = "max_tokens"
	StopMaxTurnRequests StopReason = "max_turn_requests"
	StopRefusal         StopReason = "refusal"
)

// IsCanceled reports whether the program ended the turn because it was canceled.
func (r StopReason) IsCanceled() bool {
	return strings.HasPrefix(string(r), "cancel")
}

// ServerName is the name the MCP server of the tools of a session is offered under.
const ServerName = "numen"

// Update is one session update of a turn: exactly one of its fields is set. Thought is a piece of the
// reasoning of the agent.
type Update struct {
	Chunk   *Chunk
	Thought *Chunk
	Plan    *Plan
	Tool    *ToolUpdate
}

// Chunk is a piece of the answer or of the reasoning of the agent. MessageID is empty where the agent names
// no message.
type Chunk struct {
	MessageID string
	Text      string
}

// Plan is the plan the agent reports, whole each time.
type Plan struct {
	Entries []PlanEntry
}

// PlanEntry is one step of a plan, with the priority and the status the protocol names.
type PlanEntry struct {
	Content  string
	Priority string
	Status   string
}

// ToolUpdate is a tool_call (IsStart) or a tool_call_update. A field left nil or empty keeps what the
// call had. Name is a tool of the MCP server of the session without the server prefix the agent adds to
// it, read from the server and tool names the agent puts in _meta or from name, from the server and tool
// codex-acp puts in the input under the title it builds from them, or else kept from an earlier message of
// the same call, a permission request included. It is empty for any other call: the input, the title and a
// bare name can be written by the model, so alone they do not identify the server. Arguments are the
// arguments of the tool as one JSON value. Diffs are the diff entries of the content the agent reports.
type ToolUpdate struct {
	ID        string
	IsStart   bool
	Name      string
	Title     *string
	Kind      *string
	Status    *string
	Arguments json.RawMessage
	Output    json.RawMessage
	Diffs     []Diff
}

// Diff is a change a tool call makes to a file. OldText is empty for a new file.
type Diff struct {
	Path    string
	OldText string
	NewText string
}
