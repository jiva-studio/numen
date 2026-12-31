package agentmodel

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-codex/backend/domain/reasoning"
)

func TestAModelIgnoresEmptyAndRepeatedEffortNames(t *testing.T) {
	model := New("m", "M", true, []string{"", "high", "low", "high"}, "high")

	var names []string
	for _, one := range model.Reasoning {
		names = append(names, one.Name)
	}
	if !slices.Equal(names, []string{"low", "high"}) {
		t.Errorf("the levels are %v, want [low high]", names)
	}
	if model.DefaultReasoning != "high" || !model.IsDefault || model.Name != "m" || model.Title != "M" {
		t.Errorf("the model is %+v", model)
	}
}

func TestAModelOrdersTheReportedLevelsAndDropsAnUnsupportedDefault(t *testing.T) {
	model := New("m", "M", false, []string{"future", " XHIGH ", "minimal", "low", "xhigh"}, "high")

	want := []reasoning.Level{
		{Name: "minimal", Title: "Minimal"},
		{Name: "low", Title: "Low"},
		{Name: "xhigh", Title: "Extra high"},
		{Name: "future", Title: "Future"},
	}
	if !slices.Equal(model.Reasoning, want) {
		t.Errorf("levels = %v, want %v", model.Reasoning, want)
	}
	if model.DefaultReasoning != "" {
		t.Errorf("default = %q, want no unsupported level", model.DefaultReasoning)
	}
}
