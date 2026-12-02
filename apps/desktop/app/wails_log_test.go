package app

import (
	"strings"
	"testing"
)

func TestNewWailsLogger_WritesWarningsAndErrors(t *testing.T) {
	var out strings.Builder
	logger := newWailsLogger(&out)

	logger.Warn("unregistered event name 'vault:opened'")
	logger.Error("asset not found", "path", "/index.html")

	got := out.String()
	for _, want := range []string{"level=WARN", "unregistered event name 'vault:opened'", "level=ERROR", "path=/index.html"} {
		if !strings.Contains(got, want) {
			t.Errorf("the log %q lacks %q", got, want)
		}
	}
}

func TestNewWailsLogger_LeavesOutInfo(t *testing.T) {
	var out strings.Builder
	logger := newWailsLogger(&out)

	logger.Info("window shown", "window", 1)

	if out.Len() != 0 {
		t.Errorf("an info record was written: %q", out.String())
	}
}
