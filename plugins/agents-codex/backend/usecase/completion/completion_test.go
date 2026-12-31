package completion

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/agentmodel"
)

// slowProgram is the outer edge of a completion: a program that answers once the request has ended.
type slowProgram struct{}

func (slowProgram) FindProgram() string { return "/usr/bin/codex" }

func (slowProgram) Answer(ctx context.Context, _ connection.Call, _, _ string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

type stubProgram struct {
	answer string
	err    error
}

func (stubProgram) FindProgram() string { return "/usr/bin/codex" }

func (s stubProgram) Answer(context.Context, connection.Call, string, string) (string, error) {
	return s.answer, s.err
}

type requestTimeout struct{ limit time.Duration }

func (r *requestTimeout) RequestTimeout() time.Duration { return r.limit }

type noModels struct{}

func (noModels) Get(context.Context, []string) []agentmodel.Model { return nil }

func TestRequestLimitIsTheSettingElseTwoMinutes(t *testing.T) {
	values := new(requestTimeout)
	subject, err := New(Dependencies{Settings: values, Answerer: slowProgram{}, Models: noModels{}})
	if err != nil {
		t.Fatal(err)
	}
	if got := subject.getRequestLimit(); got != 120*time.Second {
		t.Errorf("default = %v, want 120s", got)
	}
	values.limit = 45 * time.Second
	if got := subject.getRequestLimit(); got != 45*time.Second {
		t.Errorf("set to 45 = %v, want 45s", got)
	}
	values.limit = time.Nanosecond
	if got := subject.getRequestLimit(); got != time.Nanosecond {
		t.Errorf("set to 1ns = %v, want 1ns", got)
	}
	values.limit = 0
	if got := subject.getRequestLimit(); got != 120*time.Second {
		t.Errorf("invalid value = %v, want 120s", got)
	}
}

func TestNewRefusesMissingDependencies(t *testing.T) {
	values := new(requestTimeout)
	for name, deps := range map[string]Dependencies{
		"no settings": {Answerer: slowProgram{}, Models: noModels{}},
		"no answerer": {Settings: values, Models: noModels{}},
		"no models":   {Settings: values, Answerer: slowProgram{}},
	} {
		if _, err := New(deps); err == nil {
			t.Errorf("%s: New accepted missing dependency", name)
		}
	}
}

func TestCompleteAnswersAndClassifiesFailures(t *testing.T) {
	values := new(requestTimeout)
	req := &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: "hi"}}}

	okComp, err := New(Dependencies{Settings: values, Answerer: stubProgram{answer: "done"}, Models: noModels{}})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := okComp.Complete(t.Context(), connection.Call{}, req); err != nil || res.GetText() != "done" {
		t.Errorf("Complete success = (%v, %v), want done", res, err)
	}

	failComp, err := New(Dependencies{Settings: values, Answerer: stubProgram{err: errors.New("boom")}, Models: noModels{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := failComp.Complete(t.Context(), connection.Call{}, req); !connection.IsStop(err) || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("Complete runErr = %v, want a stop, unavailable, without the text of the program", err)
	}

	values.limit = 20 * time.Millisecond
	slowComp, err := New(Dependencies{Settings: values, Answerer: slowProgram{}, Models: noModels{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := slowComp.Complete(t.Context(), connection.Call{}, req); err == nil {
		t.Error("Complete timeout succeeded, want try-next error")
	} else if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("Complete timeout = %v, want try-next error", err)
	}
}

func TestCompleteKeepsTheWaitRequestedByTheProgram(t *testing.T) {
	failure := connection.NewTryNextError(connection.ReasonRateLimited, 4*time.Second)
	subject, err := New(Dependencies{Settings: new(requestTimeout), Answerer: stubProgram{err: failure}, Models: noModels{}})
	if err != nil {
		t.Fatal(err)
	}
	request := &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: "hi"}}}
	result, err := subject.Complete(t.Context(), connection.Call{}, request)
	if result != nil || !errors.Is(err, failure) {
		t.Errorf("Complete = %v, %v, want the program's rate limit", result, err)
	}
}

// missingProgram is a program that is not installed.
type missingProgram struct{ stubProgram }

func (missingProgram) FindProgram() string { return "" }

func TestARequestWithoutAQuestionIsInvalid(t *testing.T) {
	subject, err := New(Dependencies{Settings: new(requestTimeout), Answerer: stubProgram{answer: "done"}, Models: noModels{}})
	if err != nil {
		t.Fatal(err)
	}
	for name, request := range map[string]*llm.CompleteRequest{
		"no message":   {},
		"system only":  {Messages: []*llm.Message{{Role: "system", Text: "be brief"}}},
		"unknown role": {Messages: []*llm.Message{{Role: "tool", Text: "x"}, {Role: "user", Text: "hi"}}},
	} {
		_, err := subject.Complete(t.Context(), connection.Call{}, request)
		if !connection.IsStop(err) || err.Error() != connection.ReasonInvalidRequest.String() {
			t.Errorf("%s: Complete = %v, want a stop for an invalid request", name, err)
		}
	}
}

func TestAMissingProgramIsUnavailable(t *testing.T) {
	subject, err := New(Dependencies{Settings: new(requestTimeout), Answerer: missingProgram{}, Models: noModels{}})
	if err != nil {
		t.Fatal(err)
	}

	_, err = subject.Complete(t.Context(), connection.Call{}, &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: "hi"}}})

	if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("Complete = %v (tryNext=%v wait=%v), want try-next wait 0, unavailable", err, isTryNext, wait)
	}
}
