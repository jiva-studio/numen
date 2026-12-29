package catalog

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/plugintest"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/model"
)

// fakeProgram is the outer edge of the catalog: the program that lists the models.
type fakeProgram struct {
	items    []model.Model
	err      error
	commands [][]string
}

func (f *fakeProgram) List(_ context.Context, command []string) ([]model.Model, error) {
	f.commands = append(f.commands, command)
	return f.items, f.err
}

func TestTheCacheKeepsTheListFor10MinutesAndTheFailureFor30Seconds(t *testing.T) {
	if modelListLimit != 25*time.Second {
		t.Errorf("modelListLimit = %v, want 25s", modelListLimit)
	}
	if listLifetime != 10*time.Minute {
		t.Errorf("listLifetime = %v, want 10m", listLifetime)
	}
	if failureBackoff != 30*time.Second {
		t.Errorf("failureBackoff = %v, want 30s", failureBackoff)
	}
}

func TestTheModelsOfTheProgramAreListedFoldedByLevel(t *testing.T) {
	program := &fakeProgram{items: []model.Model{
		{Name: "m-high", Title: "Model (High)"}, {Name: "m-low", Title: "Model (Low)"}, {Name: "m-custom", Title: "Custom"},
	}}

	got := New(program).List(t.Context(), "/opt/agy")

	if len(got) != 2 || got[0].Name != "m" || len(got[0].Levels) != 2 || got[1].Name != "m-custom" {
		t.Fatalf("the models are %+v", got)
	}
	if len(program.commands) != 1 || !slices.Equal(program.commands[0], []string{"/opt/agy"}) {
		t.Errorf("the models were listed with %v", program.commands)
	}
}

func TestTheModelsAreReadFromDiskAfterARestartOfThePlugin(t *testing.T) {
	plugintest.GrantStorage(t)
	New(&fakeProgram{items: []model.Model{{Name: "m", Title: "Model"}}}).List(t.Context(), "/opt/agy")
	restarted := &fakeProgram{}

	got := New(restarted).List(t.Context(), "/opt/agy")

	if len(got) != 1 || got[0].Name != "m" || len(restarted.commands) != 0 {
		t.Errorf("the models after a restart are %+v, listed with %v", got, restarted.commands)
	}
}

func TestAProgramWhoseListFailsHasNoModels(t *testing.T) {
	program := &fakeProgram{items: []model.Model{{Name: "partial", Title: "Partial"}}, err: errors.New("no list")}

	if got := New(program).List(t.Context(), "/opt/agy"); len(got) != 0 {
		t.Errorf("the models are %+v", got)
	}
}

func TestAModelAndALevelResolveToTheListedModel(t *testing.T) {
	program := &fakeProgram{items: []model.Model{{Name: "m-high", Title: "Model (High)"}, {Name: "m-low", Title: "Model (Low)"}}}

	if got := New(program).ResolveModel(t.Context(), "/opt/agy", "m", "low"); got != "m-low" {
		t.Errorf("resolved to %q, want m-low", got)
	}
}

func TestADefaultModelIsNotResolved(t *testing.T) {
	program := &fakeProgram{}
	cat := New(program)

	for _, name := range []string{model.DefaultName, ""} {
		if got := cat.ResolveModel(t.Context(), "/opt/agy", name, "high"); got != name || len(program.commands) != 0 {
			t.Errorf("ResolveModel(%q) = %q after listing with %v", name, got, program.commands)
		}
	}
}
