package completion

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/model"
)

// slowProgram is the outer edge of a completion: a program that answers once the request has ended.
type slowProgram struct{}

func (slowProgram) FindProgram() string { return "/usr/bin/claude" }

func (slowProgram) GetEnvironment() []string { return nil }

func (slowProgram) Answer(ctx context.Context, _ connection.Call, _, _ string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

type stubSettings struct{ timeout time.Duration }

func (s *stubSettings) Get() settings.Values { return settings.Values{RequestTimeout: s.timeout} }

type noModels struct{}

func (noModels) List(context.Context, string, []string, []string) ([]model.Model, bool) {
	return nil, true
}

func TestRequestLimitIsTheSettingElseTwoMinutes(t *testing.T) {
	values := new(stubSettings)
	subject, err := New(Dependencies{Settings: values, Answerer: slowProgram{}, Models: noModels{}})
	if err != nil {
		t.Fatal(err)
	}
	if got := subject.getRequestLimit(); got != 120*time.Second {
		t.Errorf("default = %v, want 120s", got)
	}
	values.timeout = 45 * time.Second
	if got := subject.getRequestLimit(); got != 45*time.Second {
		t.Errorf("set to 45 = %v, want 45s", got)
	}
	values.timeout = 0
	if got := subject.getRequestLimit(); got != 120*time.Second {
		t.Errorf("invalid value = %v, want 120s", got)
	}
	values.timeout = time.Nanosecond
	if got := subject.getRequestLimit(); got != time.Nanosecond {
		t.Errorf("1ns value = %v, want 1ns", got)
	}
}

func TestNewRefusesMissingDependencies(t *testing.T) {
	values := new(stubSettings)
	for _, deps := range []Dependencies{
		{Settings: nil, Answerer: slowProgram{}, Models: noModels{}},
		{Settings: values, Answerer: nil, Models: noModels{}},
		{Settings: values, Answerer: slowProgram{}, Models: nil},
	} {
		if _, err := New(deps); err == nil {
			t.Errorf("New(%+v) accepted missing dependency", deps)
		}
	}
}

type answerFunc func(ctx context.Context) (string, error)

func (answerFunc) FindProgram() string { return "/usr/bin/claude" }

func (answerFunc) GetEnvironment() []string { return nil }

func (f answerFunc) Answer(ctx context.Context, _ connection.Call, _, _ string) (string, error) {
	return f(ctx)
}

func TestCompleteHandlesRunErrors(t *testing.T) {
	req := &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: "hi"}}}
	values := new(stubSettings)

	tryNextSubj, err := New(Dependencies{
		Settings: values,
		Answerer: answerFunc(func(context.Context) (string, error) {
			return "", connection.NewTryNextError(connection.ReasonRateLimited, 0)
		}),
		Models: noModels{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tryNextSubj.Complete(t.Context(), connection.Call{}, req); err == nil {
		t.Error("expected TryNext error")
	} else if _, isTryNext := connection.IsTryNext(err); !isTryNext {
		t.Errorf("err = %v, want TryNext", err)
	}

	stopSubj, err := New(Dependencies{
		Settings: values,
		Answerer: answerFunc(func(context.Context) (string, error) {
			return "", errors.New("other error")
		}),
		Models: noModels{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stopSubj.Complete(t.Context(), connection.Call{}, req); !connection.IsStop(err) || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("err = %v, want a stop, unavailable, without the text of the program", err)
	}

	okSubj, err := New(Dependencies{
		Settings: values,
		Answerer: answerFunc(func(context.Context) (string, error) {
			return "done", nil
		}),
		Models: noModels{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := okSubj.Complete(t.Context(), connection.Call{}, req); err != nil || res.GetText() != "done" {
		t.Errorf("Complete = (%v, %v), want (\"done\", nil)", res, err)
	}
}

type missingProgram struct{}

func (missingProgram) FindProgram() string      { return "" }
func (missingProgram) GetEnvironment() []string { return nil }
func (missingProgram) Answer(context.Context, connection.Call, string, string) (string, error) {
	return "", nil
}

type stubModels struct {
	items      []model.Model
	isFallback bool
}

func (m stubModels) List(context.Context, string, []string, []string) ([]model.Model, bool) {
	return m.items, !m.isFallback
}

func TestDefaultModelTitleFromClaudeCodeInitializeResponse(t *testing.T) {
	raw, err := os.ReadFile("../../model/testdata/initialize-response.json")
	if err != nil {
		t.Fatal(err)
	}
	items, err := model.Parse(strings.NewReader(string(raw)), "r1")
	if err != nil {
		t.Fatal(err)
	}
	subject, err := New(Dependencies{
		Settings: new(stubSettings), Answerer: slowProgram{}, Models: stubModels{items: items},
	})
	if err != nil {
		t.Fatal(err)
	}
	listed, err := subject.ListModels(t.Context(), connection.Call{}, connection.OptionsQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Options) != len(items) {
		t.Fatalf("model count = %d, want %d", len(listed.Options), len(items))
	}
	for i, option := range listed.Options {
		title := items[i].DisplayName
		if items[i].Value == model.DefaultName {
			title = "Default · Sonnet 5.5"
		}
		if option.Value != items[i].Value || option.Title != title {
			t.Errorf("option %d = %+v, want value %q and title %q", i, option, items[i].Value, title)
		}
	}
}

func TestDefaultModelTitleWithoutANameInTheCatalog(t *testing.T) {
	for _, items := range [][]model.Model{
		{{Value: model.DefaultName, DisplayName: "Default (recommended)"}, {Value: "sonnet", DisplayName: "Sonnet"}},
		{{Value: model.DefaultName, DisplayName: "Default (recommended)", ResolvedModel: "custom"}, {Value: "sonnet", DisplayName: "Sonnet", ResolvedModel: "other"}},
		{{Value: model.DefaultName, DisplayName: "Default (recommended)", ResolvedModel: "custom"}, {Value: "alias", ResolvedModel: "custom"}},
	} {
		subject, err := New(Dependencies{
			Settings: new(stubSettings), Answerer: slowProgram{}, Models: stubModels{items: items},
		})
		if err != nil {
			t.Fatal(err)
		}
		listed, err := subject.ListModels(t.Context(), connection.Call{}, connection.OptionsQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if len(listed.Options) != len(items) || listed.Options[0].Title != "Default (recommended)" {
			t.Errorf("title for %v = %+v", items, listed.Options)
		}
	}
}

func TestAListOfFallbackModelsIsPartial(t *testing.T) {
	for _, isFallback := range []bool{false, true} {
		subject, err := New(Dependencies{
			Settings: new(stubSettings), Answerer: slowProgram{},
			Models: stubModels{items: model.GetFallback(), isFallback: isFallback},
		})
		if err != nil {
			t.Fatal(err)
		}
		listed, err := subject.ListModels(t.Context(), connection.Call{}, connection.OptionsQuery{})
		if err != nil || listed.IsPartial != isFallback {
			t.Errorf("a list with isFallback %v = (%+v, %v)", isFallback, listed, err)
		}
	}
}

func TestCompleteValidationAndModelListing(t *testing.T) {
	values := new(stubSettings)
	models := stubModels{items: []model.Model{
		{Value: "m1", DisplayName: "", SupportsEffort: false},
		{Value: "m2", DisplayName: "Model Two", SupportsEffort: true, EffortLevels: []string{"low", "high"}},
	}}

	// Invalid request: empty messages and unknown role.
	subj, err := New(Dependencies{Settings: values, Answerer: slowProgram{}, Models: models})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := subj.Complete(t.Context(), connection.Call{}, &llm.CompleteRequest{}); !connection.IsStop(err) {
		t.Errorf("empty messages err = %v, want stop", err)
	}
	if _, _, err := splitMessages([]*llm.Message{{Role: "system", Text: "sys"}}); !errors.Is(err, errNoQuestion) {
		t.Errorf("system-only err = %v, want errNoQuestion", err)
	}
	if _, _, err := splitMessages([]*llm.Message{{Role: "tool", Text: "x"}}); err == nil {
		t.Error("expected error for unknown role")
	}

	// Timeout returns TryNext with zero wait.
	values.timeout = 100 * time.Microsecond
	if _, err := subj.Complete(t.Context(), connection.Call{}, &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: "hi"}}}); err == nil {
		t.Fatal("expected timeout error")
	} else if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("timeout err = %v (tryNext=%v wait=%v), want try-next wait 0", err, isTryNext, wait)
	}

	// ListModels falls back to Value when DisplayName is empty.
	listed, err := subj.ListModels(t.Context(), connection.Call{}, connection.OptionsQuery{})
	if err != nil || len(listed.Options) != 2 || listed.Options[0].Title != "m1" || listed.Options[1].Title != "Model Two" {
		t.Errorf("ListModels = (%+v, %v)", listed, err)
	}

	// ListReasoningLevels skips non-matching first model and returns levels of second.
	levels, err := subj.ListReasoningLevels(t.Context(), connection.Call{Options: map[string]string{llm.OptionModel: "m2"}})
	if err != nil || len(levels) != 2 || levels[0].Value != "low" || levels[1].Value != "high" {
		t.Errorf("ListReasoningLevels(m2) = (%+v, %v)", levels, err)
	}

	// Missing program returns TryNext with zero wait for Complete and ListReasoningLevels.
	missing, err := New(Dependencies{Settings: values, Answerer: missingProgram{}, Models: models})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := missing.Complete(t.Context(), connection.Call{}, &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: "hi"}}}); err == nil {
		t.Fatal("expected error for missing program")
	} else if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("missing Complete = (tryNext=%v wait=%v)", isTryNext, wait)
	}
	if _, err := missing.ListReasoningLevels(t.Context(), connection.Call{Options: map[string]string{llm.OptionModel: "m2"}}); err == nil {
		t.Fatal("expected error for missing program in ListReasoningLevels")
	} else if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 {
		t.Errorf("missing ListReasoningLevels = (tryNext=%v wait=%v)", isTryNext, wait)
	}
	if _, err := missing.ListModels(t.Context(), connection.Call{}, connection.OptionsQuery{}); err == nil {
		t.Error("ListModels of a missing program returned no error")
	} else if _, isTryNext := connection.IsTryNext(err); !isTryNext {
		t.Errorf("missing ListModels = %v, want try-next", err)
	}
}
