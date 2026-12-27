package completion

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/domain/reasoning"
)

// slowProgram is the outer edge of a completion: a program that answers once the request has ended.
type slowProgram struct{}

func (slowProgram) FindProgram() string { return "/usr/bin/agy" }

func (slowProgram) Answer(ctx context.Context, _ connection.Call, _ string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

type stubProgram struct {
	answer string
	err    error
}

func (stubProgram) FindProgram() string { return "/usr/bin/agy" }

func (s stubProgram) Answer(context.Context, connection.Call, string) (string, error) {
	return s.answer, s.err
}

type requestTimeout struct{ limit time.Duration }

func (r *requestTimeout) RequestTimeout() time.Duration { return r.limit }

type noModels struct{}

func (noModels) List(context.Context, string) []reasoning.Family { return nil }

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
		t.Errorf("Complete timeout = %v (tryNext=%v wait=%v), want try-next wait 0", err, isTryNext, wait)
	}
}

type missingProgram struct{}

func (missingProgram) FindProgram() string { return "" }
func (missingProgram) Answer(context.Context, connection.Call, string) (string, error) {
	return "", nil
}

type stubFamilies struct{ items []reasoning.Family }

func (f stubFamilies) List(context.Context, string) []reasoning.Family { return f.items }

func TestCompleteValidationAndFamilyListing(t *testing.T) {
	values := new(requestTimeout)
	families := stubFamilies{items: []reasoning.Family{
		{Name: "f1", Title: ""},
		{Name: "f2", Title: "Family Two", Levels: []reasoning.Level{{Name: "low", Title: "Low"}, {Name: "high", Title: "High"}}},
	}}

	subj, err := New(Dependencies{Settings: values, Answerer: slowProgram{}, Models: families})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := subj.Complete(t.Context(), connection.Call{}, &llm.CompleteRequest{}); !connection.IsStop(err) {
		t.Errorf("empty messages err = %v, want stop", err)
	}
	if _, err := writeRequest([]*llm.Message{{Role: "system", Text: "sys"}}); !errors.Is(err, errNoQuestion) {
		t.Errorf("system-only err = %v, want errNoQuestion", err)
	}
	if _, err := writeRequest([]*llm.Message{{Role: "tool", Text: "x"}}); err == nil {
		t.Error("expected error for unknown role")
	}

	listed, err := subj.ListModels(t.Context(), connection.Call{}, connection.OptionsQuery{})
	if err != nil || len(listed.Options) != 2 || listed.Options[0].Title != "f1" || listed.Options[1].Title != "Family Two" {
		t.Errorf("ListModels = (%+v, %v)", listed, err)
	}
	levels, err := subj.ListReasoningLevels(t.Context(), connection.Call{Options: map[string]string{llm.OptionModel: "f2"}})
	if err != nil || len(levels) != 2 || levels[0].Value != "low" || levels[1].Value != "high" {
		t.Errorf("ListReasoningLevels(f2) = (%+v, %v)", levels, err)
	}

	missing, err := New(Dependencies{Settings: values, Answerer: missingProgram{}, Models: families})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := missing.Complete(t.Context(), connection.Call{}, &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: "hi"}}}); err == nil {
		t.Fatal("expected error for missing program")
	} else if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("missing Complete = (tryNext=%v wait=%v)", isTryNext, wait)
	}
	if _, err := missing.ListReasoningLevels(t.Context(), connection.Call{Options: map[string]string{llm.OptionModel: "f2"}}); err == nil {
		t.Fatal("expected error for missing program in ListReasoningLevels")
	} else if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 {
		t.Errorf("missing ListReasoningLevels = (tryNext=%v wait=%v)", isTryNext, wait)
	}
}
