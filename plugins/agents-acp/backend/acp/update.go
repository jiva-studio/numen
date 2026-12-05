package acp

import (
	"encoding/json"
	"maps"
	"slices"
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

// rawToolUpdate is the part of a tool_call, a tool_call_update or the tool call of a permission request
// that the client reads.
type rawToolUpdate struct {
	SessionUpdate      string          `json:"sessionUpdate"`
	ToolCallID         string          `json:"toolCallId"`
	Name               *string         `json:"name"`
	Title              *string         `json:"title"`
	Kind               *string         `json:"kind"`
	Status             *string         `json:"status"`
	RawInput           json.RawMessage `json:"rawInput"`
	RawOutput          json.RawMessage `json:"rawOutput"`
	Content            []rawContent    `json:"content"`
	ClaudeCodeToolName string          `json:"-"`
	MetaToolName       string          `json:"-"`
	MetaKeys           []string        `json:"-"`
	IsMetaNamingServer bool            `json:"-"`
}

// rawContent is one entry of the content of a tool call; the client reads the entries of the type diff.
type rawContent struct {
	Type    string `json:"type"`
	Path    string `json:"path"`
	OldText string `json:"oldText"`
	NewText string `json:"newText"`
}

// UnmarshalJSON reads the fields and the tool name an agent adds under _meta, in the keys each agent fixes:
// claudeCode.toolName (Claude Code), toolName (Qwen Code), gemini-cli.mcp (Gemini CLI) and goose.toolCall
// (goose).
func (r *rawToolUpdate) UnmarshalJSON(data []byte) error {
	type fields rawToolUpdate
	if err := json.Unmarshal(data, (*fields)(r)); err != nil {
		return err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}
	meta, isSet := keys["_meta"]
	if !isSet {
		return nil
	}
	var named struct {
		ClaudeCode struct {
			ToolName string `json:"toolName"`
		} `json:"claudeCode"`
		ToolName string `json:"toolName"`
		Goose    struct {
			ToolCall struct {
				ToolName      string `json:"toolName"`
				ExtensionName string `json:"extensionName"`
			} `json:"toolCall"`
		} `json:"goose"`
	}
	if err := json.Unmarshal(meta, &named); err != nil {
		return err
	}
	var metaKeys map[string]json.RawMessage
	if isDecoded(meta, &metaKeys) {
		r.MetaKeys = slices.Sorted(maps.Keys(metaKeys))
	}
	r.IsMetaNamingServer = hasServerName(string(meta))
	r.ClaudeCodeToolName = named.ClaudeCode.ToolName
	if name, isServed := cutServerPrefix(named.ToolName); isServed {
		r.MetaToolName = name
	}
	if name, isServed := readGeminiServedTool(meta); isServed {
		r.MetaToolName = name
	}
	if goose := named.Goose.ToolCall; goose.ExtensionName == ServerName {
		if name, isServed := strings.CutPrefix(goose.ToolName, ServerName+"__"); isServed {
			r.MetaToolName = name
		}
	}
	return nil
}

func readGeminiServedTool(meta json.RawMessage) (string, bool) {
	var keys map[string]json.RawMessage
	if !isDecoded(meta, &keys) {
		return "", false
	}
	var gemini struct {
		MCP map[string]json.RawMessage `json:"mcp"`
	}
	if !isDecoded(keys["gemini-cli"], &gemini) {
		return "", false
	}
	var server, tool string
	if !isDecoded(gemini.MCP["server_name"], &server) || server != ServerName {
		return "", false
	}
	if !isDecoded(gemini.MCP["tool_name"], &tool) || tool == "" {
		return "", false
	}
	return tool, true
}

func (r *rawToolUpdate) readServedTool() (string, json.RawMessage) {
	arguments := r.RawInput
	if !isValue(arguments) {
		arguments = nil
	}
	if name, isServed := cutServerPrefix(r.ClaudeCodeToolName); isServed {
		return name, arguments
	}
	if r.MetaToolName != "" {
		return r.MetaToolName, arguments
	}
	if r.Name != nil {
		if name, isServed := cutServerPrefix(*r.Name); isServed {
			return name, arguments
		}
	}
	if name, codexArguments, isServed := r.readCodexServedTool(); isServed {
		return name, codexArguments
	}
	return "", arguments
}

func (r *rawToolUpdate) readCodexServedTool() (string, json.RawMessage, bool) {
	var input struct {
		Server    string          `json:"server"`
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if r.Title == nil || !isDecoded(r.RawInput, &input) || input.Server != ServerName || input.Tool == "" {
		return "", nil, false
	}
	// Other agents report the arguments the model wrote as rawInput; only codex-acp builds this title from
	// the server and the tool: "Tool: <server>/<tool>" in 0.16.0, "<server>: <tool>" in 2.13.0.
	if *r.Title != "Tool: "+ServerName+"/"+input.Tool && *r.Title != ServerName+": "+input.Tool {
		return "", nil, false
	}
	if !isValue(input.Arguments) {
		return input.Tool, nil, true
	}
	return input.Tool, input.Arguments, true
}

func (r *rawToolUpdate) isNamingServer() bool {
	return r.IsMetaNamingServer || (r.Title != nil && hasServerName(*r.Title)) || (r.Name != nil && hasServerName(*r.Name))
}

func hasServerName(text string) bool {
	return strings.Contains(strings.ToLower(text), ServerName)
}

func cutServerPrefix(name string) (string, bool) {
	return strings.CutPrefix(name, "mcp__"+ServerName+"__")
}

func isValue(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != "null"
}

func (s *Session) readUpdate(params json.RawMessage, handler Handler) error {
	if handler == nil {
		return nil
	}
	var envelope struct {
		SessionID string          `json:"sessionId"`
		Update    json.RawMessage `json:"update"`
	}
	if !isDecoded(params, &envelope) || envelope.SessionID != s.id {
		return nil
	}
	var head struct {
		SessionUpdate string `json:"sessionUpdate"`
	}
	if !isDecoded(envelope.Update, &head) {
		return nil
	}
	var update *Update
	switch head.SessionUpdate {
	case "agent_message_chunk":
		if chunk := readChunk(envelope.Update); chunk != nil {
			update = &Update{Chunk: chunk, Thought: nil, Plan: nil, Tool: nil}
		}
	case "agent_thought_chunk":
		if chunk := readChunk(envelope.Update); chunk != nil {
			update = &Update{Chunk: nil, Thought: chunk, Plan: nil, Tool: nil}
		}
	case "plan":
		update = readPlan(envelope.Update)
	case "tool_call", "tool_call_update":
		update = s.readToolUpdate(envelope.Update)
	}
	if update == nil {
		return nil
	}
	return handler.HandleUpdate(*update)
}

func isDecoded(raw json.RawMessage, value any) bool {
	return json.Unmarshal(raw, value) == nil
}

func readChunk(raw json.RawMessage) *Chunk {
	var chunk struct {
		MessageID string `json:"messageId"`
		Content   struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if json.Unmarshal(raw, &chunk) != nil || chunk.Content.Type != keyText || chunk.Content.Text == "" {
		return nil
	}
	return &Chunk{MessageID: chunk.MessageID, Text: chunk.Content.Text}
}

func readPlan(raw json.RawMessage) *Update {
	var plan struct {
		Entries []struct {
			Content  string `json:"content"`
			Priority string `json:"priority"`
			Status   string `json:"status"`
		} `json:"entries"`
	}
	if json.Unmarshal(raw, &plan) != nil {
		return nil
	}
	entries := make([]PlanEntry, 0, len(plan.Entries))
	for _, one := range plan.Entries {
		entries = append(entries, PlanEntry{Content: one.Content, Priority: one.Priority, Status: one.Status})
	}
	return &Update{Chunk: nil, Thought: nil, Plan: &Plan{Entries: entries}, Tool: nil}
}

func (s *Session) readToolUpdate(raw json.RawMessage) *Update {
	var reported rawToolUpdate
	if json.Unmarshal(raw, &reported) != nil || reported.ToolCallID == "" {
		return nil
	}
	name, arguments := reported.readServedTool()
	switch {
	case name != "":
		s.names[reported.ToolCallID] = name
	case s.names[reported.ToolCallID] != "":
		name = s.names[reported.ToolCallID]
	default:
		s.warnOfUnreadTool(&reported)
	}
	output := reported.RawOutput
	if !isValue(output) {
		output = nil
	}
	var diffs []Diff
	for _, one := range reported.Content {
		if one.Type == "diff" && one.Path != "" {
			diffs = append(diffs, Diff{Path: one.Path, OldText: one.OldText, NewText: one.NewText})
		}
	}
	return &Update{Chunk: nil, Thought: nil, Plan: nil, Tool: &ToolUpdate{
		ID: reported.ToolCallID, IsStart: reported.SessionUpdate == "tool_call", Name: name,
		Title: reported.Title, Kind: reported.Kind, Status: reported.Status,
		Arguments: arguments, Output: output, Diffs: diffs,
	}}
}

func (s *Session) answerPermission(params json.RawMessage, handler Handler) map[string]any {
	var request struct {
		SessionID string        `json:"sessionId"`
		ToolCall  rawToolUpdate `json:"toolCall"`
		Options   []struct {
			OptionID string `json:"optionId"`
			Kind     string `json:"kind"`
		} `json:"options"`
	}
	if !isDecoded(params, &request) {
		return nil
	}
	kinds := make(map[string]string, len(request.Options))
	for _, option := range request.Options {
		if _, isListed := kinds[option.Kind]; !isListed {
			kinds[option.Kind] = option.OptionID
		}
	}
	name := s.readPermissionTool(request.SessionID, &request.ToolCall)
	if handler != nil && request.SessionID == s.id && name != "" && handler.IsAllowed(name) {
		if option, isOffered := kinds["allow_once"]; isOffered {
			return selectOption(option)
		}
	}
	for _, kind := range []string{"reject_once", "reject_always"} {
		if option, isOffered := kinds[kind]; isOffered {
			return selectOption(option)
		}
	}
	return nil
}

func (s *Session) readPermissionTool(sessionID string, call *rawToolUpdate) string {
	name, _ := call.readServedTool()
	if name == "" {
		s.warnOfUnreadTool(call)
		return s.names[call.ToolCallID]
	}
	if sessionID == s.id && call.ToolCallID != "" {
		s.names[call.ToolCallID] = name
	}
	return name
}

func (s *Session) warnOfUnreadTool(call *rawToolUpdate) {
	if s.log == nil || s.isUnreadWarned || s.names[call.ToolCallID] != "" || !call.isNamingServer() {
		return
	}
	s.isUnreadWarned = true
	s.log.Warn("a tool call names numen but no numen tool is read from it", "agent", s.program, "meta", call.MetaKeys)
}

func selectOption(option string) map[string]any {
	return map[string]any{keyOutcome: map[string]any{keyOutcome: "selected", "optionId": option}}
}
