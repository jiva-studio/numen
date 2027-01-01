package completion_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/agents"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/usecase/completion"
)

const maxAnswerBytes = 4 << 20

// stubSessions opens one session and records what is asked of it.
type stubSessions struct {
	session *stubSession
	err     error
	starts  []acp.Start
}

func (s *stubSessions) OpenSession(ctx context.Context, start acp.Start) (ports.Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.starts = append(s.starts, start)
	if s.err != nil {
		return nil, s.err
	}
	return s.session, nil
}

// stubSession answers a turn with the updates, the reason and the errors the test gives it. A hanging
// turn ends with its context.
type stubSession struct {
	updates      []acp.Update
	reason       acp.StopReason
	isHanging    bool
	modelErr     error
	reasoningErr error
	promptErr    error
	closeErr     error
	calls        []string
	prompts      [][]string
	deadline     time.Time
}

func (s *stubSession) GetReference() (string, bool) { return "", false }

func (s *stubSession) SetModel(ctx context.Context, model string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.calls = append(s.calls, "model "+model)
	return s.modelErr
}

func (s *stubSession) SetReasoning(ctx context.Context, level string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.calls = append(s.calls, "reasoning "+level)
	return s.reasoningErr
}

func (s *stubSession) Prompt(ctx context.Context, texts []string, handler acp.Handler) (acp.StopReason, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.calls = append(s.calls, "prompt")
	s.prompts = append(s.prompts, texts)
	if handler.IsAllowed("note_read") {
		s.calls = append(s.calls, "allow a tool")
	}
	s.deadline, _ = ctx.Deadline()
	if s.isHanging {
		<-ctx.Done()
		return "", ctx.Err()
	}
	for _, update := range s.updates {
		if err := handler.HandleUpdate(update); err != nil {
			return "", err
		}
	}
	return s.reason, s.promptErr
}

func (s *stubSession) Close(context.Context) error {
	s.calls = append(s.calls, "close")
	return s.closeErr
}

func (s *stubSession) Stop() error {
	s.calls = append(s.calls, "stop")
	return nil
}

type stubListings struct {
	models acp.SessionModels
	agents []agents.Agent
}

func (l *stubListings) GetListing(_ context.Context, agent agents.Agent) acp.SessionModels {
	l.agents = append(l.agents, agent)
	return l.models
}

type requestTimeout time.Duration

func (r requestTimeout) RequestTimeout() time.Duration { return time.Duration(r) }

func findInBin(name string) (string, error) { return "/bin/" + name, nil }

func newCompletion(t *testing.T, sessions ports.Sessions, limit time.Duration) *completion.Completion {
	t.Helper()
	subject, err := completion.New(completion.Dependencies{
		Settings: requestTimeout(limit), Sessions: sessions, Listings: new(stubListings), LookPath: findInBin,
	})
	if err != nil {
		t.Fatal(err)
	}
	return subject
}

func newCall(options map[string]string) connection.Call {
	return connection.Call{Type: "acp", Fields: map[string]string{"program": "agent"}, Options: options}
}

func newQuestion() *llm.CompleteRequest {
	return &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: "Why do tides turn?"}}}
}

func newChunks(texts ...string) []acp.Update {
	updates := make([]acp.Update, 0, len(texts))
	for _, text := range texts {
		updates = append(updates, acp.Update{Chunk: &acp.Chunk{Text: text}})
	}
	return updates
}

func checkUnavailableError(t *testing.T, err error) {
	t.Helper()
	retryAfter, isTryNext := connection.IsTryNext(err)
	if !isTryNext || retryAfter != 0 || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("the error is %v (retry after %v), want try the next at once, unavailable", err, retryAfter)
	}
}

func TestNewRequiresTheSettingsTheSessionsAndTheListings(t *testing.T) {
	sessions, listings := new(stubSessions), new(stubListings)
	for name, deps := range map[string]completion.Dependencies{
		"no settings": {Sessions: sessions, Listings: listings},
		"no sessions": {Settings: requestTimeout(0), Listings: listings},
		"no listings": {Settings: requestTimeout(0), Sessions: sessions},
	} {
		if _, err := completion.New(deps); err == nil {
			t.Errorf("%s: New returned no error", name)
		}
	}
}

func TestCompleteReturnsTheTextOfOneTurnInASessionWithoutTools(t *testing.T) {
	for _, reason := range []acp.StopReason{acp.StopEndTurn, acp.StopMaxTokens, acp.StopMaxTurnRequests} {
		session := &stubSession{updates: append([]acp.Update{{}}, newChunks(" the moon ", "pulls the sea \n")...), reason: reason}
		sessions := &stubSessions{session: session}
		request := &llm.CompleteRequest{Messages: []*llm.Message{
			{Role: "system", Text: "Be brief."},
			{Role: "system", Text: "Use plain words."},
			{Role: "user", Text: "Why do tides turn?"},
			{Role: "assistant", Text: "Do you mean the sea?"},
			{Text: "Yes."},
		}}

		result, err := newCompletion(t, sessions, 0).Complete(
			t.Context(), newCall(map[string]string{llm.OptionModel: "m2", llm.OptionReasoning: "high"}), request)

		if err != nil || result.GetText() != "the moon pulls the sea" {
			t.Errorf("%s: Complete = %q, %v, want the text of the turn", reason, result.GetText(), err)
		}
		if want := []acp.Start{{Command: []string{"/bin/agent"}}}; !reflect.DeepEqual(sessions.starts, want) {
			t.Errorf("%s: the sessions were opened with %+v, want %+v", reason, sessions.starts, want)
		}
		if want := []string{"model m2", "reasoning high", "prompt", "close"}; !slices.Equal(session.calls, want) {
			t.Errorf("%s: the session got %q, want %q", reason, session.calls, want)
		}
		wantTexts := []string{
			"Be brief.\n\nUse plain words.",
			"User:\nWhy do tides turn?\n\nAssistant:\nDo you mean the sea?\n\nUser:\nYes.",
		}
		if len(session.prompts) != 1 || !slices.Equal(session.prompts[0], wantTexts) {
			t.Errorf("%s: the prompts are %q, want one of %q", reason, session.prompts, wantTexts)
		}
	}
}

func TestOneMessageIsPromptedAsItIs(t *testing.T) {
	session := &stubSession{updates: newChunks("the moon"), reason: acp.StopEndTurn}

	if _, err := newCompletion(t, &stubSessions{session: session}, 0).Complete(t.Context(), newCall(nil), newQuestion()); err != nil {
		t.Fatal(err)
	}

	if len(session.prompts) != 1 || !slices.Equal(session.prompts[0], []string{"", "Why do tides turn?"}) {
		t.Errorf("the prompts are %q, want no instructions and the question", session.prompts)
	}
}

func TestAFailedSessionIsAStopWithoutTheTextOfTheProgram(t *testing.T) {
	errProgram := errors.New("not signed in")
	turn := []string{"model ", "reasoning ", "prompt", "close"}
	for name, one := range map[string]struct {
		openErr error
		session *stubSession
		want    []string
	}{
		"the program opens no session": {openErr: errProgram, session: new(stubSession)},
		"the model cannot be set":      {session: &stubSession{modelErr: errProgram}, want: []string{"model ", "close"}},
		"the reasoning cannot be set":  {session: &stubSession{reasoningErr: errProgram}, want: []string{"model ", "reasoning ", "close"}},
		"the turn fails after a text":  {session: &stubSession{updates: newChunks("the"), promptErr: errProgram}, want: turn},
		"the program rejects the turn": {session: &stubSession{updates: newChunks("no"), reason: acp.StopRefusal}, want: turn},
		"the answer is blank":          {session: &stubSession{updates: newChunks("  "), reason: acp.StopEndTurn}, want: turn},
		"the session cannot be closed": {session: &stubSession{updates: newChunks("the moon"), reason: acp.StopEndTurn, closeErr: errProgram}, want: turn},
		"the answer is over four MiB":  {session: &stubSession{updates: newChunks(strings.Repeat("a", maxAnswerBytes), "x"), reason: acp.StopEndTurn}, want: turn},
	} {
		result, err := newCompletion(t, &stubSessions{session: one.session, err: one.openErr}, 0).Complete(t.Context(), newCall(nil), newQuestion())

		if result != nil || !connection.IsStop(err) || err.Error() != connection.ReasonUnavailable.String() {
			t.Errorf("%s: Complete = %v, %v, want a stop, unavailable", name, result, err)
		}
		if !slices.Equal(one.session.calls, one.want) {
			t.Errorf("%s: the session got %q, want %q", name, one.session.calls, one.want)
		}
	}
}

func TestAnAnswerOfFourMiBIsReturnedWhole(t *testing.T) {
	answer := strings.Repeat("a", maxAnswerBytes)
	session := &stubSession{updates: newChunks(answer), reason: acp.StopEndTurn}

	result, err := newCompletion(t, &stubSessions{session: session}, 0).Complete(t.Context(), newCall(nil), newQuestion())

	if err != nil || result.GetText() != answer {
		t.Errorf("Complete returned %d bytes and %v, want %d bytes", len(result.GetText()), err, len(answer))
	}
}

func TestATurnThatOutlastsTheRequestTimeoutIsUnavailable(t *testing.T) {
	for setting, limit := range map[time.Duration]time.Duration{0: 2 * time.Minute, 45 * time.Second: 45 * time.Second} {
		synctest.Test(t, func(t *testing.T) {
			session := &stubSession{isHanging: true}
			subject := newCompletion(t, &stubSessions{session: session}, setting)
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			want, _ := ctx.Deadline()

			_, err := subject.Complete(t.Context(), newCall(nil), newQuestion())

			checkUnavailableError(t, err)
			if !session.deadline.Equal(want) {
				t.Errorf("with the setting %v the turn had to end by %v, want %v", setting, session.deadline, want)
			}
		})
	}
}

func TestACanceledCallReturnsTheCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		subject := newCompletion(t, &stubSessions{session: &stubSession{isHanging: true}}, 0)
		ended := make(chan error, 1)
		go func() {
			_, err := subject.Complete(ctx, newCall(nil), newQuestion())
			ended <- err
		}()
		synctest.Wait()

		cancel()

		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Errorf("Complete = %v, want the cancellation", err)
		}
	})
}

func TestARequestWithNothingToAnswerOrNoProgramIsInvalid(t *testing.T) {
	for name, one := range map[string]struct {
		program  string
		messages []*llm.Message
	}{
		"no program":        {program: "  ", messages: newQuestion().GetMessages()},
		"no message":        {program: "agent"},
		"instructions only": {program: "agent", messages: []*llm.Message{{Role: "system", Text: "Be brief."}}},
		"unknown role":      {program: "agent", messages: []*llm.Message{{Role: "tool", Text: "x"}, {Role: "user", Text: "Why?"}}},
	} {
		sessions := new(stubSessions)
		call := connection.Call{Type: "acp", Fields: map[string]string{"program": one.program}}

		_, err := newCompletion(t, sessions, 0).Complete(t.Context(), call, &llm.CompleteRequest{Messages: one.messages})

		if !connection.IsStop(err) || err.Error() != connection.ReasonInvalidRequest.String() {
			t.Errorf("%s: Complete = %v, want a stop for an invalid request", name, err)
		}
		if len(sessions.starts) != 0 {
			t.Errorf("%s: %d sessions were opened", name, len(sessions.starts))
		}
	}
}

func TestAProgramThatIsNotFoundIsUnavailable(t *testing.T) {
	for name, lookPath := range map[string]completion.LookPath{
		"no such program": func(string) (string, error) { return "", errors.New("not found") },
		"no lookup":       nil,
	} {
		t.Run(name, func(t *testing.T) {
			sessions := new(stubSessions)
			subject, err := completion.New(completion.Dependencies{
				Settings: requestTimeout(0), Sessions: sessions, Listings: new(stubListings), LookPath: lookPath,
			})
			if err != nil {
				t.Fatal(err)
			}

			_, err = subject.Complete(t.Context(), newCall(nil), newQuestion())

			checkUnavailableError(t, err)
			if len(sessions.starts) != 0 {
				t.Errorf("%d sessions were opened", len(sessions.starts))
			}
		})
	}
}

func TestTheModelsAreListedByTheirNameOrElseTheirID(t *testing.T) {
	listings := &stubListings{models: acp.SessionModels{Models: []acp.Model{
		{ID: "org/model-a"}, {ID: "m2", Name: "OpenRouter/DeepSeek R1 0528"}, {ID: "m3", Name: "Sonnet 5.5"},
		{ID: "m4", Name: "/model"}, {ID: "m5", Name: "provider/"},
	}}}

	listed, err := newLister(t, listings).ListModels(t.Context(), newCall(nil), connection.OptionsQuery{})

	want := connection.ListedOptions{Options: []connection.Option{
		{Value: "org/model-a", Title: "org · model-a"}, {Value: "m2", Title: "OpenRouter · DeepSeek R1 0528"},
		{Value: "m3", Title: "Sonnet 5.5"}, {Value: "m4", Title: "/model"}, {Value: "m5", Title: "provider/"},
	}}
	if err != nil || !reflect.DeepEqual(listed, want) {
		t.Errorf("ListModels = %+v, %v, want %+v", listed, err, want)
	}
	if len(listings.agents) != 1 || !slices.Equal(listings.agents[0].Command, []string{"/bin/agent"}) {
		t.Errorf("the models were read of %+v, want the program of the call", listings.agents)
	}
}

func TestTheReasoningLevelsAreThoseOfTheCurrentModelAlone(t *testing.T) {
	subject := newLister(t, &stubListings{models: acp.SessionModels{
		Current: "m1", Levels: []acp.Level{{Name: "low", Title: "Low"}, {Name: "high", Title: "High"}},
	}})
	levels := []connection.Option{{Value: "low", Title: "Low"}, {Value: "high", Title: "High"}}
	for model, want := range map[string][]connection.Option{"": levels, "m1": levels, "m2": nil} {
		listed, err := subject.ListReasoningLevels(t.Context(), newCall(map[string]string{llm.OptionModel: model}))
		if err != nil || !reflect.DeepEqual(listed, want) {
			t.Errorf("the levels of the model %q are %+v, %v, want %+v", model, listed, err, want)
		}
	}
}

func TestTheListsOfACallWithoutAProgramAreInvalid(t *testing.T) {
	subject := newLister(t, new(stubListings))
	call := connection.Call{Type: "acp"}
	if _, err := subject.ListModels(t.Context(), call, connection.OptionsQuery{}); !connection.IsStop(err) {
		t.Errorf("ListModels = %v, want a stop", err)
	}
	if _, err := subject.ListReasoningLevels(t.Context(), call); !connection.IsStop(err) {
		t.Errorf("ListReasoningLevels = %v, want a stop", err)
	}
}

func newLister(t *testing.T, listings completion.Listings) *completion.Completion {
	t.Helper()
	subject, err := completion.New(completion.Dependencies{
		Settings: requestTimeout(0), Sessions: new(stubSessions), Listings: listings, LookPath: findInBin,
	})
	if err != nil {
		t.Fatal(err)
	}
	return subject
}
