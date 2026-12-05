package settings_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/domain/settings"
)

func TestAnswerLengthIsReadFromTheCamelCaseKey(t *testing.T) {
	got := settings.Apply(settings.Settings{}, map[string]string{"maxTokens": "1024"})

	if got.MaxTokens == nil || *got.MaxTokens != 1024 {
		t.Errorf("max tokens = %v, want 1024", got.MaxTokens)
	}
}

func TestAnswerLengthIsNotReadFromTheSnakeCaseKey(t *testing.T) {
	got := settings.Apply(settings.Settings{}, map[string]string{"max_tokens": "1024"})

	if got.MaxTokens != nil {
		t.Errorf("max tokens = %d, want none", *got.MaxTokens)
	}
}

func TestASettingAbsentFromTheValuesKeepsItsValue(t *testing.T) {
	got := settings.Apply(settings.Settings{}, map[string]string{"temperature": "0.5"})
	got = settings.Apply(got, map[string]string{"maxSteps": "7"})

	if got.Temperature == nil || *got.Temperature != 0.5 || got.MaxSteps != 7 {
		t.Errorf("the settings are %+v", got)
	}
}

func TestTheStepLimitIsTwentyFiveUntilOneIsConfigured(t *testing.T) {
	var current settings.Settings
	if current.MaxSteps != 0 || current.GetMaxTokens() != 0 {
		t.Fatalf("initial settings = %+v, want zero MaxSteps and GetMaxTokens", current)
	}
	before := current.GetMaxSteps()
	current = settings.Apply(current, map[string]string{"maxSteps": "1"})
	one := current.GetMaxSteps()
	current = settings.Apply(current, map[string]string{"maxSteps": "5"})
	for _, invalid := range []string{"0", "-3", "bad", "999999999999999999999"} {
		current = settings.Apply(current, map[string]string{"maxSteps": invalid})
	}

	if after := current.GetMaxSteps(); before != 25 || one != 1 || after != 5 {
		t.Errorf("the limits are %d, %d and %d, want 25, 1 and 5", before, one, after)
	}
}
