package completion

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/agents"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/settings"
)

type scriptedACPProcess struct {
	out           chan []byte
	stopCh        chan struct{}
	sessionNewRes string
	setConfigErr  string
	promptErr     string
	answer        string
	stopReason    string
	closeErr      error
	promptSent    bool
}

func (p *scriptedACPProcess) Dir() string    { return "/tmp" }
func (p *scriptedACPProcess) Stderr() string { return "" }

func (p *scriptedACPProcess) Send(line []byte) error {
	var msg struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
	}
	if err := json.Unmarshal(line, &msg); err != nil {
		return err
	}
	id := string(msg.ID)
	switch msg.Method {
	case "initialize":
		p.out <- []byte(`{"jsonrpc":"2.0","id":` + id + `,"result":{"protocolVersion":1,"agentCapabilities":{}}}`)
	case "session/new":
		res := p.sessionNewRes
		if res == "" {
			res = `{"sessionId":"s1"}`
		}
		p.out <- []byte(`{"jsonrpc":"2.0","id":` + id + `,"result":` + res + `}`)
	case "session/set_config_option":
		if p.setConfigErr != "" {
			p.out <- []byte(`{"jsonrpc":"2.0","id":` + id + `,"error":{"code":-1,"message":"` + p.setConfigErr + `"}}`)
			return nil
		}
		p.out <- []byte(`{"jsonrpc":"2.0","id":` + id + `,"result":{}}`)
	case "session/prompt":
		p.promptSent = true
		if p.answer != "" {
			p.out <- []byte(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"` + p.answer + `"}}}}`)
		}
		if p.promptErr != "" {
			p.out <- []byte(`{"jsonrpc":"2.0","id":` + id + `,"error":{"code":-1,"message":"` + p.promptErr + `"}}`)
			return nil
		}
		reason := p.stopReason
		if reason == "" {
			reason = string(acp.StopEndTurn)
		}
		p.out <- []byte(`{"jsonrpc":"2.0","id":` + id + `,"result":{"stopReason":"` + reason + `"}}`)
	}
	return nil
}

func (p *scriptedACPProcess) Receive() ([]byte, error) {
	select {
	case line := <-p.out:
		return line, nil
	case <-p.stopCh:
		return nil, io.EOF
	}
}

func (p *scriptedACPProcess) Close() error {
	select {
	case <-p.stopCh:
	default:
		close(p.stopCh)
	}
	return p.closeErr
}

type scriptedLauncher struct {
	proc *scriptedACPProcess
}

func (l scriptedLauncher) Launch(context.Context, string, []string) (acp.Process, error) {
	return l.proc, nil
}

type staticListings struct {
	models acp.SessionModels
}

func (l staticListings) GetListing(context.Context, agents.Agent) acp.SessionModels {
	return l.models
}

func TestCompleteTimeoutRetryAfterZeroAndUnknownRole(t *testing.T) {
	lookPath := func(name string) (string, error) { return "/bin/" + name, nil }
	call := connection.Call{Type: "acp", Fields: map[string]string{"program": "agent"}}

	timeoutSettings := new(settings.Settings)
	timeoutSettings.Apply(map[string]string{"requestTimeout": "0.02"})
	subject, err := New(Dependencies{
		Timer:    new(clocktest.Fake),
		Settings: timeoutSettings,
		Launcher: stubLauncher{hang: true},
		Listings: fakeListings{},
		LookPath: lookPath,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = subject.Complete(t.Context(), call, &llm.CompleteRequest{
		Messages: []*llm.Message{{Role: "user", Text: "hello"}},
	})
	retryAfter, isTryNext := connection.IsTryNext(err)
	if !isTryNext || retryAfter != 0 {
		t.Fatalf("Complete(timeout) = (%v, retryAfter=%v), want TryNextError with 0 delay", err, retryAfter)
	}

	_, err = subject.Complete(t.Context(), call, &llm.CompleteRequest{
		Messages: []*llm.Message{{Role: "tool", Text: "hello"}},
	})
	if !connection.IsStop(err) {
		t.Fatalf("Complete(unknown role) = %v, want StopError", err)
	}

	if _, _, err := splitMessages([]*llm.Message{{Role: "tool", Text: "hi"}}); err == nil || !strings.Contains(err.Error(), "unknown role") {
		t.Fatalf("splitMessages(unknown role) = %v, want unknown role error", err)
	}
}

func TestAnswerErrorsAndStopReasons(t *testing.T) {
	agent := agents.Agent{Command: []string{"/bin/agent"}}
	errClose := errors.New("close error")

	t.Run("open error is returned", func(t *testing.T) {
		subject, err := New(Dependencies{
			Timer:    new(clocktest.Fake),
			Settings: new(settings.Settings),
			Launcher: absentLauncher{},
			Listings: fakeListings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := subject.answer(t.Context(), agent, connection.Call{}, []string{"", "hi"}); err == nil {
			t.Fatal("expected error when open fails")
		}
	})

	t.Run("close error is joined onto successful answer", func(t *testing.T) {
		proc := &scriptedACPProcess{
			out:      make(chan []byte, 8),
			stopCh:   make(chan struct{}),
			answer:   "ok",
			closeErr: errClose,
		}
		subject, err := New(Dependencies{
			Timer:    new(clocktest.Fake),
			Settings: new(settings.Settings),
			Launcher: scriptedLauncher{proc: proc},
			Listings: fakeListings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = subject.answer(t.Context(), agent, connection.Call{}, []string{"", "hi"})
		if !errors.Is(err, errClose) {
			t.Fatalf("got error %v, want joined %v", err, errClose)
		}
	})

	t.Run("SetModel error aborts before prompt", func(t *testing.T) {
		proc := &scriptedACPProcess{
			out:    make(chan []byte, 8),
			stopCh: make(chan struct{}),
			answer: "should-not-run",
		}
		subject, err := New(Dependencies{
			Timer:    new(clocktest.Fake),
			Settings: new(settings.Settings),
			Launcher: scriptedLauncher{proc: proc},
			Listings: fakeListings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		call := connection.Call{Options: map[string]string{llm.OptionModel: "missing-model"}}
		if _, err := subject.answer(t.Context(), agent, call, []string{"", "hi"}); err == nil {
			t.Fatal("expected SetModel error")
		}
		if proc.promptSent {
			t.Fatal("prompt must not be sent after SetModel error")
		}
	})

	t.Run("SetReasoning error aborts before prompt", func(t *testing.T) {
		proc := &scriptedACPProcess{
			out:    make(chan []byte, 8),
			stopCh: make(chan struct{}),
			sessionNewRes: `{"sessionId":"s1","configOptions":[{"id":"think","category":"thought_level",` +
				`"type":"select","currentValue":"low","options":[{"value":"low","name":"Low"},{"value":"high","name":"High"}]}]}`,
			setConfigErr: "reasoning rejected",
			answer:       "should-not-run",
		}
		subject, err := New(Dependencies{
			Timer:    new(clocktest.Fake),
			Settings: new(settings.Settings),
			Launcher: scriptedLauncher{proc: proc},
			Listings: fakeListings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		call := connection.Call{Options: map[string]string{llm.OptionReasoning: "high"}}
		if _, err := subject.answer(t.Context(), agent, call, []string{"", "hi"}); err == nil {
			t.Fatal("expected SetReasoning error")
		}
		if proc.promptSent {
			t.Fatal("prompt must not be sent after SetReasoning error")
		}
	})

	t.Run("Prompt error discards partial text", func(t *testing.T) {
		proc := &scriptedACPProcess{
			out:       make(chan []byte, 8),
			stopCh:    make(chan struct{}),
			answer:    "partial",
			promptErr: "turn failed",
		}
		subject, err := New(Dependencies{
			Timer:    new(clocktest.Fake),
			Settings: new(settings.Settings),
			Launcher: scriptedLauncher{proc: proc},
			Listings: fakeListings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		text, err := subject.answer(t.Context(), agent, connection.Call{}, []string{"", "hi"})
		if err == nil || text != "" {
			t.Fatalf("answer = (%q, %v), want (\"\", error)", text, err)
		}
	})

	t.Run("accepts max_tokens and max_turn_requests and rejects unexpected stop reason", func(t *testing.T) {
		for _, reason := range []acp.StopReason{acp.StopMaxTokens, acp.StopMaxTurnRequests} {
			proc := &scriptedACPProcess{
				out:        make(chan []byte, 8),
				stopCh:     make(chan struct{}),
				answer:     "hello",
				stopReason: string(reason),
			}
			subject, err := New(Dependencies{
				Timer:    new(clocktest.Fake),
				Settings: new(settings.Settings),
				Launcher: scriptedLauncher{proc: proc},
				Listings: fakeListings{},
			})
			if err != nil {
				t.Fatal(err)
			}
			text, err := subject.answer(t.Context(), agent, connection.Call{}, []string{"", "hi"})
			if err != nil || text != "hello" {
				t.Fatalf("reason %q: answer = (%q, %v), want (\"hello\", nil)", reason, text, err)
			}
		}

		proc := &scriptedACPProcess{
			out:        make(chan []byte, 8),
			stopCh:     make(chan struct{}),
			answer:     "hello",
			stopReason: string(acp.StopRefusal),
		}
		subject, err := New(Dependencies{
			Timer:    new(clocktest.Fake),
			Settings: new(settings.Settings),
			Launcher: scriptedLauncher{proc: proc},
			Listings: fakeListings{},
		})
		if err != nil {
			t.Fatal(err)
		}
		text, err := subject.answer(t.Context(), agent, connection.Call{}, []string{"", "hi"})
		if err == nil || text != "" {
			t.Fatalf("unexpected stop reason: answer = (%q, %v), want (\"\", error)", text, err)
		}
	})
}

func TestListModelsAndReasoningLevels(t *testing.T) {
	lookPath := func(name string) (string, error) { return "/bin/" + name, nil }
	listings := staticListings{
		models: acp.SessionModels{
			Current: "m1",
			Models: []acp.Model{
				{ID: "org/model-a", Name: ""},
				{ID: "m2", Name: "OpenRouter/DeepSeek"},
			},
			Levels: []acp.Level{
				{Name: "high", Title: "High"},
			},
		},
	}
	subject, err := New(Dependencies{
		Timer:    new(clocktest.Fake),
		Settings: new(settings.Settings),
		Launcher: absentLauncher{},
		Listings: listings,
		LookPath: lookPath,
	})
	if err != nil {
		t.Fatal(err)
	}

	validCall := connection.Call{Type: "acp", Fields: map[string]string{"program": "agent"}}

	listed, err := subject.ListModels(t.Context(), validCall, connection.OptionsQuery{})
	if err != nil {
		t.Fatalf("ListModels error: %v", err)
	}
	if len(listed.Options) != 2 || listed.Options[0].Title != "org · model-a" || listed.Options[1].Title != "OpenRouter · DeepSeek" {
		t.Fatalf("ListModels = %+v", listed.Options)
	}

	badCall := connection.Call{Type: "acp", Fields: map[string]string{"program": ""}}
	if _, err := subject.ListReasoningLevels(t.Context(), badCall); !connection.IsStop(err) {
		t.Fatalf("ListReasoningLevels(empty program) = %v, want StopError", err)
	}

	levelsDefault, err := subject.ListReasoningLevels(t.Context(), validCall)
	if err != nil || len(levelsDefault) != 1 || levelsDefault[0].Value != "high" {
		t.Fatalf("ListReasoningLevels(default) = (%+v, %v), want [high]", levelsDefault, err)
	}

	currentCall := connection.Call{
		Type:    "acp",
		Fields:  map[string]string{"program": "agent"},
		Options: map[string]string{llm.OptionModel: "m1"},
	}
	levelsCurrent, err := subject.ListReasoningLevels(t.Context(), currentCall)
	if err != nil || len(levelsCurrent) != 1 || levelsCurrent[0].Value != "high" {
		t.Fatalf("ListReasoningLevels(current model) = (%+v, %v), want [high]", levelsCurrent, err)
	}

	otherCall := connection.Call{
		Type:    "acp",
		Fields:  map[string]string{"program": "agent"},
		Options: map[string]string{llm.OptionModel: "m2"},
	}
	levelsOther, err := subject.ListReasoningLevels(t.Context(), otherCall)
	if err != nil || len(levelsOther) != 0 {
		t.Fatalf("ListReasoningLevels(other model) = (%+v, %v), want empty", levelsOther, err)
	}
}
