package acpclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/ports"
)

const (
	protocolVersion = 1
	// methodNotFound is the JSON-RPC error code for a method the client does not serve.
	methodNotFound = -32601
	// permissionRefused is the JSON-RPC error code for a permission request that offers no option to
	// reject.
	permissionRefused = -32000

	methodPrompt  = "session/prompt"
	methodCancel  = "session/cancel"
	methodClose   = "session/close"
	methodSetting = "session/set_config_option"

	// cancelGrace is how long a canceled turn waits for the program to end it before the program is
	// stopped.
	cancelGrace = 2 * time.Second
	// closeLimit is how long the program has to end a session before it is stopped.
	closeLimit = 5 * time.Second

	// JSON object keys and values of the protocol that more than one message uses.
	keyName      = "name"
	keySessionID = "sessionId"
	keyText      = "text"
	keyValue     = "value"
	keyOutcome   = "outcome"
)

var (
	errNoModelChoice = errors.New("the agent offers no choice of model")
	errNoHTTPServers = errors.New("the agent takes no MCP server over HTTP")
)

// Session is one ACP session with an agent program started for it alone. It grants a permission only
// where the handler of the turn allows the tool, or, where the request names none, the tool the agent
// reported for the call. It rejects every other request once, which lets the turn go on. A failed program
// is reported by the first line of its error output that starts with "error:", else by its last line.
type Session struct {
	link           link
	lifecycle      ports.Lifecycle
	timer          ports.Timer
	program        string
	id             string
	isResumed      bool
	canResume      bool
	canLoad        bool
	canClose       bool
	hasHTTPServers bool
	choice         choice
	updates        updateReader
	end            programEnd
}

// updateReader reads the messages of the agent that carry the updates of a turn and the requests for permission.
type updateReader interface {
	readUpdate(sessionID string, params json.RawMessage, handler acp.Handler) error
	answerPermission(sessionID string, params json.RawMessage, handler acp.Handler) map[string]any
}

func openSession(ctx context.Context, launcher ports.Launcher, timer ports.Timer, start acp.Start) (*Session, error) {
	// The program outlives ctx, which bounds the opening alone; Close ends it.
	if len(start.Command) == 0 {
		return nil, errors.New("no command starts the agent")
	}
	program := getProgramName(start.Command[0])
	proc, err := launcher.Launch(context.WithoutCancel(ctx), program, start.Command)
	if err != nil {
		return nil, err
	}
	s := &Session{
		link: newWire(proc), lifecycle: proc, timer: timer, program: program, id: "", isResumed: false,
		canResume: false, canLoad: false, canClose: false, hasHTTPServers: false,
		choice:  choice{models: nil, current: "", modelOption: "", thoughtOption: "", thoughtLevels: nil, thoughtCurrent: ""},
		updates: newUpdates(program, start.Log), end: &endLatch{once: sync.Once{}, err: nil, isStopped: atomic.Bool{}},
	}
	if err := s.initialize(ctx); err != nil {
		return nil, errors.Join(err, s.stop())
	}
	if len(start.Servers) > 0 && !s.hasHTTPServers {
		return nil, errors.Join(fmt.Errorf("%w: %s", errNoHTTPServers, program), s.stop())
	}
	if err := s.open(ctx, start); err != nil {
		return nil, errors.Join(err, s.stop())
	}
	if s.isResumed && s.choice.current == "" && len(s.choice.models) == 0 {
		s.choice.current = start.ResumeModel
	}
	return s, nil
}

// GetReference returns the session and whether this process restored it.
func (s *Session) GetReference() (string, bool) { return s.id, s.isResumed }

// GetListing returns the models the agent reported for the session, and the levels of the current one.
func (s *Session) GetListing() acp.SessionModels {
	return s.choice.getListing()
}

// SetModel makes the agent answer with model. An empty model or the current one changes nothing.
func (s *Session) SetModel(ctx context.Context, model string) error {
	if model == "" || model == s.choice.current {
		return nil
	}
	if len(s.choice.models) == 0 {
		return fmt.Errorf("%w: %s", errNoModelChoice, s.program)
	}
	if !s.choice.hasModel(model) {
		return fmt.Errorf("%s offers no model %q", s.program, model)
	}
	var err error
	if s.choice.modelOption != "" {
		_, err = s.call(ctx, methodSetting, map[string]any{keySessionID: s.id, "configId": s.choice.modelOption, keyValue: model}, nil)
	} else {
		_, err = s.call(ctx, "session/set_model", map[string]any{keySessionID: s.id, "modelId": model}, nil)
	}
	if err != nil {
		return err
	}
	s.choice.current = model
	return nil
}

// SetReasoning makes the agent think at level. A level the agent does not report changes nothing.
func (s *Session) SetReasoning(ctx context.Context, level string) error {
	if level == "" || level == s.choice.thoughtCurrent || !s.choice.hasLevel(level) {
		return nil
	}
	if _, err := s.call(ctx, methodSetting, map[string]any{keySessionID: s.id, "configId": s.choice.thoughtOption, keyValue: level}, nil); err != nil {
		return err
	}
	s.choice.thoughtCurrent = level
	return nil
}

// Prompt sends the texts as one turn, passes each update of the turn to handler, and returns the stop
// reason of the program. When ctx ends, the turn is canceled with session/cancel and the program is
// stopped if it does not end the turn within a grace period. The error of a failed HandleUpdate is
// returned as it is; the session is not usable after an error.
func (s *Session) Prompt(ctx context.Context, texts []string, handler acp.Handler) (acp.StopReason, error) {
	blocks := make([]map[string]any, 0, len(texts))
	for _, text := range texts {
		if text != "" {
			blocks = append(blocks, map[string]any{"type": keyText, keyText: text})
		}
	}
	result, err := s.call(ctx, methodPrompt, map[string]any{keySessionID: s.id, "prompt": blocks}, handler)
	if err != nil {
		return "", err
	}
	var reply struct {
		StopReason acp.StopReason `json:"stopReason"`
	}
	if err := json.Unmarshal(result, &reply); err != nil {
		return "", fmt.Errorf("read the end of the turn of %s: %w", s.program, err)
	}
	return reply.StopReason, nil
}

// Close ends the session, then the program. The program has a limited time to end the session, whether
// ctx has ended or not.
func (s *Session) Close(ctx context.Context) error {
	var err error
	if s.canClose && s.id != "" && !s.end.isEnded() {
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeLimit)
		_, err = s.call(closing, methodClose, map[string]any{keySessionID: s.id}, nil)
		cancel()
	}
	return errors.Join(err, s.stop())
}

// Stop ends the program without ending the session first; a turn that runs ends with an error. The
// program is ended once, whichever of Close and Stop comes first, and both return the error of that end.
func (s *Session) Stop() error {
	return s.stop()
}

func (s *Session) stop() error {
	s.halt()
	return s.end.getError()
}

func (s *Session) halt() {
	s.end.run(s.lifecycle.Close)
}

func getProgramName(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
