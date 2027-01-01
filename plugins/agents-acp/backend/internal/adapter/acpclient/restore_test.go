package acpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/ports"
)

func tryRestore(t *testing.T, lines ...string) (*Session, *stubProcess, error) {
	t.Helper()
	proc := &stubProcess{dir: "/work", recvFn: makeLineQueue(lines...)}
	launcher := &stubLauncher{launchFn: func(context.Context, string, []string) (ports.Process, error) { return proc, nil }}
	session, err := openSession(t.Context(), launcher, new(clocktest.Fake), acp.Start{Command: []string{"agent"}, ResumeID: "s1", ResumeModel: "selected"})
	return session, proc, err
}

func TestSessionRestorationUsesOnlyAdvertisedMethods(t *testing.T) {
	for _, test := range []struct {
		name, capabilities, method string
	}{
		{"resume takes precedence", `{"sessionCapabilities":{"resume":{}},"loadSession":true}`, "session/resume"},
		{"load replays history", `{"loadSession":true}`, "session/load"},
		{"no restoration", `{"sessionCapabilities":{"resume":null}}`, "session/new"},
	} {
		t.Run(test.name, func(t *testing.T) {
			session, proc, err := tryRestore(t,
				`{"jsonrpc":"2.0","id":1,"result":{"agentCapabilities":`+test.capabilities+`}}`,
				`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"old"}}}}`,
				`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"s1"}}`,
				`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"new"}}}}`,
				`{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`,
			)
			if err != nil {
				t.Fatal(err)
			}
			var request struct {
				Method string         `json:"method"`
				Params map[string]any `json:"params"`
			}
			if err := json.Unmarshal(proc.sentAt(1), &request); err != nil {
				t.Fatal(err)
			}
			id, resumed := session.GetReference()
			if request.Method != test.method || request.Params["cwd"] != "/work" || id != "s1" || resumed != (test.method != "session/new") {
				t.Fatalf("method=%s, id=%q, resumed=%v", request.Method, id, resumed)
			}
			if resumed && request.Params["sessionId"] != "s1" {
				t.Fatal("missing session ID")
			}
			handler := &stubHandler{}
			if _, err := session.Prompt(t.Context(), []string{"next"}, handler); err != nil {
				t.Fatal(err)
			}
			if len(handler.updates) != 1 || handler.updates[0].Chunk.Text != "new" {
				t.Fatalf("updates = %#v", handler.updates)
			}
		})
	}
}

func TestOnlyAMissingSessionMayStartANewOne(t *testing.T) {
	for _, code := range []int{-32002, -32603} {
		session, proc, err := tryRestore(t,
			`{"jsonrpc":"2.0","id":1,"result":{"agentCapabilities":{"sessionCapabilities":{"resume":{}}}}}`,
			fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"error":{"code":%d,"message":"session not found"}}`, code),
			`{"jsonrpc":"2.0","id":3,"result":{"sessionId":"new"}}`,
		)
		if code == -32603 {
			if err == nil || proc.sentCount() != 2 {
				t.Fatalf("unexpected restart after a session error: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		id, resumed := session.GetReference()
		if proc.sentCount() != 3 || id != "new" || resumed || strings.Contains(string(proc.sentAt(2)), "sessionId") {
			t.Fatalf("id = %q, resumed = %v, count = %d", id, resumed, proc.sentCount())
		}
	}
}

func TestRestoredModelWithoutAListing(t *testing.T) {
	for _, test := range []struct{ result, current string }{
		{`{}`, "selected"},
		{`{"models":{"currentModelId":"other"}}`, "other"},
		{`{"models":{"availableModels":[{"modelId":"other"}]}}`, ""},
	} {
		session, proc, err := tryRestore(t,
			`{"jsonrpc":"2.0","id":1,"result":{"agentCapabilities":{"sessionCapabilities":{"resume":{}}}}}`,
			`{"jsonrpc":"2.0","id":2,"result":`+test.result+`}`,
		)
		if err != nil || session.GetListing().Current != test.current {
			t.Fatalf("restored model for %s = %v, error = %v", test.result, session.GetListing(), err)
		}
		if err := session.SetModel(t.Context(), "selected"); (err == nil) != (test.current == "selected") || proc.sentCount() != 2 {
			t.Fatalf("model update for %s = %v, count = %d", test.result, err, proc.sentCount())
		}
	}
}
