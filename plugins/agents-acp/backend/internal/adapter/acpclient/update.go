package acpclient

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/permission"
)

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
	if goose := named.Goose.ToolCall; goose.ExtensionName == acp.ServerName {
		if name, isServed := strings.CutPrefix(goose.ToolName, acp.ServerName+"__"); isServed {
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
	if !isDecoded(gemini.MCP["server_name"], &server) || server != acp.ServerName {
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
	if r.Title == nil || !isDecoded(r.RawInput, &input) || input.Server != acp.ServerName || input.Tool == "" {
		return "", nil, false
	}
	// Other agents report the arguments the model wrote as rawInput; only codex-acp builds this title from
	// the server and the tool: "Tool: <server>/<tool>" in 0.16.0, "<server>: <tool>" in 2.13.0.
	if *r.Title != "Tool: "+acp.ServerName+"/"+input.Tool && *r.Title != acp.ServerName+": "+input.Tool {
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
	return strings.Contains(strings.ToLower(text), acp.ServerName)
}

func cutServerPrefix(name string) (string, bool) {
	return strings.CutPrefix(name, "mcp__"+acp.ServerName+"__")
}

func isValue(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != jsonNull
}

func (u *updates) readUpdate(sessionID string, params json.RawMessage, handler acp.Handler) error {
	if handler == nil {
		return nil
	}
	var envelope struct {
		SessionID string          `json:"sessionId"`
		Update    json.RawMessage `json:"update"`
	}
	if !isDecoded(params, &envelope) || envelope.SessionID != sessionID {
		return nil
	}
	var head struct {
		SessionUpdate string `json:"sessionUpdate"`
	}
	if !isDecoded(envelope.Update, &head) {
		return nil
	}
	var update *acp.Update
	switch head.SessionUpdate {
	case "agent_message_chunk":
		if chunk := readChunk(envelope.Update); chunk != nil {
			update = &acp.Update{Chunk: chunk, Thought: nil, Plan: nil, Tool: nil}
		}
	case "agent_thought_chunk":
		if chunk := readChunk(envelope.Update); chunk != nil {
			update = &acp.Update{Chunk: nil, Thought: chunk, Plan: nil, Tool: nil}
		}
	case "plan":
		update = readPlan(envelope.Update)
	case "tool_call", "tool_call_update":
		update = u.readToolUpdate(envelope.Update)
	}
	if update == nil {
		return nil
	}
	return handler.HandleUpdate(*update)
}

func isDecoded(raw json.RawMessage, value any) bool {
	return json.Unmarshal(raw, value) == nil
}

func readChunk(raw json.RawMessage) *acp.Chunk {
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
	return &acp.Chunk{MessageID: chunk.MessageID, Text: chunk.Content.Text}
}

func readPlan(raw json.RawMessage) *acp.Update {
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
	entries := make([]acp.PlanEntry, 0, len(plan.Entries))
	for _, one := range plan.Entries {
		entries = append(entries, acp.PlanEntry{Content: one.Content, Priority: one.Priority, Status: one.Status})
	}
	return &acp.Update{Chunk: nil, Thought: nil, Plan: &acp.Plan{Entries: entries}, Tool: nil}
}

func (u *updates) readToolUpdate(raw json.RawMessage) *acp.Update {
	var reported rawToolUpdate
	if json.Unmarshal(raw, &reported) != nil || reported.ToolCallID == "" {
		return nil
	}
	name, arguments := reported.readServedTool()
	switch {
	case name != "":
		u.names[reported.ToolCallID] = name
	case u.names[reported.ToolCallID] != "":
		name = u.names[reported.ToolCallID]
	default:
		u.warnOfUnreadTool(&reported)
	}
	output := reported.RawOutput
	if !isValue(output) {
		output = nil
	}
	var diffs []acp.Diff
	for _, one := range reported.Content {
		if one.Type == "diff" && one.Path != "" {
			diffs = append(diffs, acp.Diff{Path: one.Path, OldText: one.OldText, NewText: one.NewText})
		}
	}
	return &acp.Update{Chunk: nil, Thought: nil, Plan: nil, Tool: &acp.ToolUpdate{
		ID: reported.ToolCallID, IsStart: reported.SessionUpdate == "tool_call", Name: name,
		Title: reported.Title, Kind: reported.Kind, Status: reported.Status,
		Arguments: arguments, Output: output, Diffs: diffs,
	}}
}

func (u *updates) answerPermission(sessionID string, params json.RawMessage, handler acp.Handler) map[string]any {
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
	options := make([]permission.Option, 0, len(request.Options))
	for _, option := range request.Options {
		options = append(options, permission.Option{ID: option.OptionID, Kind: option.Kind})
	}
	name := u.readPermissionTool(sessionID, request.SessionID, &request.ToolCall)
	isAllowed := handler != nil && request.SessionID == sessionID && name != "" && handler.IsAllowed(name)
	if option, isChosen := permission.ChooseOption(isAllowed, options); isChosen {
		return selectOption(option)
	}
	return nil
}

func (u *updates) readPermissionTool(ownID, requestID string, call *rawToolUpdate) string {
	name, _ := call.readServedTool()
	if name == "" {
		u.warnOfUnreadTool(call)
		return u.names[call.ToolCallID]
	}
	if requestID == ownID && call.ToolCallID != "" {
		u.names[call.ToolCallID] = name
	}
	return name
}

func (u *updates) warnOfUnreadTool(call *rawToolUpdate) {
	if u.log == nil || u.isUnreadWarned || u.names[call.ToolCallID] != "" || !call.isNamingServer() {
		return
	}
	u.isUnreadWarned = true
	u.log.Warn("a tool call names numen but no numen tool is read from it", "agent", u.program, "meta", call.MetaKeys)
}

func selectOption(option string) map[string]any {
	return map[string]any{keyOutcome: map[string]any{keyOutcome: "selected", "optionId": option}}
}

// updates reads what the agent reports about a turn: the updates of its tool calls and the requests for
// permission, and remembers the name each tool call was first reported under.
type updates struct {
	names          map[string]string
	log            acp.Log
	program        string
	isUnreadWarned bool
}

func newUpdates(program string, log acp.Log) *updates {
	return &updates{names: map[string]string{}, log: log, program: program, isUnreadWarned: false}
}
