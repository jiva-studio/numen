package limits

import (
	"testing"
	"time"
)

func TestParseTimeoutReadsAPositiveNumberOfSeconds(t *testing.T) {
	for value, want := range map[string]time.Duration{"45": 45 * time.Second, " 0.5 ": 500 * time.Millisecond} {
		if got := ParseTimeout(map[string]string{"requestTimeout": value}); got != want {
			t.Errorf("value %q: timeout = %v, want %v", value, got, want)
		}
	}
	for _, value := range []string{"", "soon", "0", "-0", "-3", "NaN", "Inf", "9223372036", "1e308"} {
		if got := ParseTimeout(map[string]string{"requestTimeout": value}); got != 0 {
			t.Errorf("value %q: timeout = %v, want none", value, got)
		}
	}
}

func TestGetLimitFallsBackToTheDefaultOfTheOperation(t *testing.T) {
	if got := GetLimit(0, "openrouter", "complete", false); got != DefaultCompleteLimit {
		t.Errorf("complete = %v, want %v", got, DefaultCompleteLimit)
	}
	if got := GetLimit(0, "openrouter", "embed", false); got != DefaultOtherLimit {
		t.Errorf("embed = %v, want %v", got, DefaultOtherLimit)
	}
	if got := GetLimit(7*time.Second, "openrouter", "embed", false); got != 7*time.Second {
		t.Errorf("a timeout of the settings = %v, want 7s", got)
	}
}

func TestOnlyAModelOfACompatibleServerHasALongFirstLimit(t *testing.T) {
	if got := GetLimit(time.Second, "openai-compatible", "complete", false); got != FirstRequestLimit {
		t.Errorf("first request = %v, want %v", got, FirstRequestLimit)
	}
	if got := GetLimit(time.Second, "openai-compatible", "complete", true); got != time.Second {
		t.Errorf("a served model = %v, want 1s", got)
	}
	if got := GetLimit(time.Second, "openrouter", "complete", false); got != time.Second {
		t.Errorf("another type = %v, want 1s", got)
	}
}
