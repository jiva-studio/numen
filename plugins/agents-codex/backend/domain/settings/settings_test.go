package settings

import (
	"testing"
	"time"
)

func TestExecutablePathIsReadFromTheCamelCaseKey(t *testing.T) {
	got := Apply(Values{}, map[string]string{"executablePath": "  /opt/bin/sample-agent  "})

	if got.ExecutablePath != "/opt/bin/sample-agent" {
		t.Errorf("executable path = %q, want /opt/bin/sample-agent", got.ExecutablePath)
	}
}

func TestExecutablePathIsNotReadFromTheSnakeCaseKey(t *testing.T) {
	got := Apply(Values{}, map[string]string{"executable_path": "/opt/bin/sample-agent"})

	if got.ExecutablePath != "" {
		t.Errorf("executable path = %q, want none", got.ExecutablePath)
	}
}

func TestUnrelatedValuesKeepTheExecutablePath(t *testing.T) {
	got := Apply(Values{ExecutablePath: "/opt/bin/sample-agent"}, map[string]string{"unrelated": "val"})

	if got.ExecutablePath != "/opt/bin/sample-agent" {
		t.Errorf("executable path = %q, want /opt/bin/sample-agent", got.ExecutablePath)
	}
}

func TestRequestTimeoutIsReadInSecondsAndInvalidValuesLeaveNone(t *testing.T) {
	for value, want := range map[string]time.Duration{
		"45":  45 * time.Second,
		"0.5": 500 * time.Millisecond,
	} {
		if got := Apply(Values{}, map[string]string{"requestTimeout": value}).RequestTimeout; got != want {
			t.Errorf("value %q: request timeout = %v, want %v", value, got, want)
		}
	}
	// 9223372035 s is the largest whole number of seconds accepted; float64 seconds hold no exact nanoseconds there.
	got := Apply(Values{}, map[string]string{"requestTimeout": "9223372035"}).RequestTimeout
	if want := 9223372035 * time.Second; got-want > time.Microsecond || want-got > time.Microsecond {
		t.Errorf("value 9223372035: request timeout = %v, want about %v", got, want)
	}
	for _, value := range []string{"", "soon", "0", "-0", "-3", "NaN", "Inf", "9223372036", "1e308"} {
		if got := Apply(Values{RequestTimeout: time.Second}, map[string]string{"requestTimeout": value}).RequestTimeout; got != 0 {
			t.Errorf("value %q: request timeout = %v, want none", value, got)
		}
	}
}
