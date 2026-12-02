package version

import (
	"strings"
	"testing"
)

func TestGetVersionLine(t *testing.T) {
	got := GetVersionLine("numen")
	want := "numen " + version
	if got != want {
		t.Errorf("GetVersionLine(%q) = %q, want %q", "numen", got, want)
	}
	if !strings.HasPrefix(got, "numen ") {
		t.Errorf("GetVersionLine(%q) = %q, want prefix %q", "numen", got, "numen ")
	}
}
