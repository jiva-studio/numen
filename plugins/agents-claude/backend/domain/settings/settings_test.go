package settings

import (
	"testing"
	"time"
)

func TestExecutablePathIsReadFromTheCamelCaseKey(t *testing.T) {
	var s Values
	s = Apply(s, map[string]string{"executablePath": "  /opt/bin/sample-agent  "})

	if got := s.ExecutablePath; got != "/opt/bin/sample-agent" {
		t.Errorf("executable path = %q, want /opt/bin/sample-agent", got)
	}
}

func TestHooksAndSkillsAreReadFromTheCamelCaseKey(t *testing.T) {
	var s Values
	s = Apply(s, map[string]string{"readsHooksAndSkills": "true"})

	if !s.MayReadHooks {
		t.Error("the program does not read hooks and skills while readsHooksAndSkills is true")
	}
}

func TestRequestTimeoutIsReadInSecondsAndInvalidValuesLeaveNone(t *testing.T) {
	var s Values
	s = Apply(s, map[string]string{"requestTimeout": "45"})
	if got := s.RequestTimeout; got != 45*time.Second {
		t.Errorf("request timeout = %v, want 45s", got)
	}
	s = Apply(s, map[string]string{"requestTimeout": "0.2"})
	if got := s.RequestTimeout; got != 200*time.Millisecond {
		t.Errorf("request timeout = %v, want 200ms", got)
	}
	s = Apply(s, map[string]string{"requestTimeout": "9223372035"})
	// float64 seconds hold no exact nanoseconds at 9223372035 s, the largest whole number accepted.
	if got, want := s.RequestTimeout, 9223372035*time.Second; got-want > time.Microsecond || want-got > time.Microsecond {
		t.Errorf("request timeout = %v, want about %v", got, want)
	}
	for _, value := range []string{"", "soon", "0", "-0.5", "-3", "NaN", "Inf", "-Inf", "9223372036"} {
		s = Apply(s, map[string]string{"requestTimeout": value})
		if got := s.RequestTimeout; got != 0 {
			t.Errorf("value %q: request timeout = %v, want none", value, got)
		}
	}
}
