package acpclient

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const recordedSessionID = "5c0f7e2a-91d4-4b6e-8a3f-2d7c1e9b4f60"

type recordedTurn struct {
	names    []string
	answers  []string
	warnings [][]any
}

type spyLog struct {
	warnings [][]any
}

func (l *spyLog) Warn(message string, args ...any) {
	l.warnings = append(l.warnings, append([]any{message}, args...))
}

func TestSessionReadsTheNumenToolNamesOfRecordedAgents(t *testing.T) {
	want := map[string]recordedTurn{
		"claude-code/claude-agent-acp-0.115.0.jsonl": {
			names: []string{"note_read", "note_read", "note_read", "note_read"}, answers: []string{"allow-once"},
		},
		"codex-acp/codex-acp-0.16.0.jsonl": {names: []string{"note_read", "note_read"}, answers: nil},
		"codex-acp/codex-acp-2.13.0.jsonl": {names: []string{"note_read", "note_read"}, answers: nil},
		"gemini-cli/gemini-cli-0.72.0.jsonl": {
			names: []string{"", "note_read"}, answers: []string{"proceed_once"},
		},
		"goose/goose-1.62.0.jsonl":         {names: []string{"note_read", "note_read"}, answers: []string{"allow_once"}},
		"qwen-code/qwen-code-0.29.4.jsonl": {names: []string{"note_read", "note_read"}, answers: []string{"proceed_once"}},
	}
	for _, file := range listRecordedTurns(t, len(want)) {
		expected, isListed := want[file]
		if !isListed {
			t.Fatalf("the recorded turn %s has no row in this test", file)
		}
		t.Run(file, func(t *testing.T) {
			got := replayRecordedTurn(t, file)
			if !slices.Equal(got.names, expected.names) {
				t.Errorf("the tool updates read the tool names %q, want %q", got.names, expected.names)
			}
			if !slices.Equal(got.answers, expected.answers) {
				t.Errorf("the permission requests were answered with the options %q, want %q", got.answers, expected.answers)
			}
		})
	}
}

func TestSessionWritesNoUnreadToolWarningForARecordedAgent(t *testing.T) {
	for _, file := range listRecordedTurns(t, 6) {
		t.Run(file, func(t *testing.T) {
			got := replayRecordedTurn(t, file)
			if len(got.warnings) != 0 {
				t.Fatalf("a recorded turn that calls the numen tool note_read wrote the warnings %v, want none", got.warnings)
			}
		})
	}
}

func TestReadUpdateWarnsOnceOfACallThatNamesNumenWithoutAKnownMetaKey(t *testing.T) {
	log := &spyLog{}
	sess := &Session{end: &endLatch{}, updates: newUpdates("qwen", log), link: &wire{transport: &stubProcess{}}, lifecycle: &stubProcess{}, program: "qwen", id: "s1"}
	for _, id := range []string{"call_1", "call_2"} {
		update := `{"sessionUpdate":"tool_call","toolCallId":"` + id + `","status":"pending",
			"title":"note_read (numen MCP Server): {\"path\":\"Garden/Tomato seedlings.md\"}","kind":"other",
			"rawInput":{"path":"Garden/Tomato seedlings.md"},"_meta":{"tool":"mcp__numen__note_read","timestamp":1764930000000}}`
		if err := sess.readUpdate(json.RawMessage(`{"sessionId":"s1","update":`+update+`}`), &stubHandler{}); err != nil {
			t.Fatalf("readUpdate: %v", err)
		}
	}
	if len(log.warnings) != 1 {
		t.Fatalf("two calls naming numen with an unknown _meta wrote the warnings %v, want one", log.warnings)
	}
	if args := log.warnings[0][1:]; !reflect.DeepEqual(args, []any{"agent", "qwen", "meta", []string{"timestamp", "tool"}}) {
		t.Fatalf("the warning named %v, want the agent qwen and the _meta keys timestamp and tool", args)
	}
}

func TestReadUpdateWritesNoWarningForAServedTool(t *testing.T) {
	log := &spyLog{}
	sess := &Session{end: &endLatch{}, updates: newUpdates("claude-code-acp", log), link: &wire{transport: &stubProcess{}}, lifecycle: &stubProcess{}, program: "claude-code-acp", id: "s1"}
	update := `{"sessionUpdate":"tool_call","toolCallId":"toolu_1","status":"pending","title":"numen: note_read",
		"kind":"other","rawInput":{"path":"Garden/Tomato seedlings.md"},"_meta":{"claudeCode":{"toolName":"mcp__numen__note_read"}}}`
	if err := sess.readUpdate(json.RawMessage(`{"sessionId":"s1","update":`+update+`}`), &stubHandler{}); err != nil {
		t.Fatalf("readUpdate: %v", err)
	}
	if len(log.warnings) != 0 {
		t.Fatalf("a call of the served note_read wrote the warnings %v, want none", log.warnings)
	}
}

func listRecordedTurns(t *testing.T, count int) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", "*", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(files))
	for _, file := range files {
		relative, err := filepath.Rel("testdata", file)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, filepath.ToSlash(relative))
	}
	if len(names) != count {
		t.Fatalf("found the recorded turns %q, want %d", names, count)
	}
	return names
}

func replayRecordedTurn(t *testing.T, file string) recordedTurn {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	proc := &stubProcess{recvFn: makeLineQueue(strings.Split(strings.TrimSpace(string(data)), "\n")...)}
	log := &spyLog{}
	sess := &Session{end: &endLatch{}, updates: newUpdates("agent", log), link: &wire{transport: proc}, lifecycle: proc, program: "agent", id: recordedSessionID}
	handler := &stubHandler{allowed: map[string]bool{"note_read": true}}
	if _, err := sess.Prompt(t.Context(), []string{"Read my note about the tomato seedlings"}, handler); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	turn := recordedTurn{names: nil, answers: nil, warnings: log.warnings}
	for _, update := range handler.updates {
		if update.Tool != nil {
			turn.names = append(turn.names, update.Tool.Name)
		}
	}
	for i := 1; i < proc.sentCount(); i++ {
		var reply struct {
			Result struct {
				Outcome struct {
					OptionID string `json:"optionId"`
				} `json:"outcome"`
			} `json:"result"`
		}
		if err := json.Unmarshal(proc.sentAt(i), &reply); err != nil {
			t.Fatal(err)
		}
		turn.answers = append(turn.answers, reply.Result.Outcome.OptionID)
	}
	return turn
}
