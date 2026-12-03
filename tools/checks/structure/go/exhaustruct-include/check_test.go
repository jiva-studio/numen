package exhaustructinclude

import (
	"os"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func TestExhaustructIncludeRule_ReportsAPatternThatMatchesNoType(t *testing.T) {
	names := []string{"example.com/a/domain/model.Model", "example.com/a/domain/model.Vector"}
	got := getUnmatchedPatterns([]string{`example\.com/a/domain/model\.Model$`, `example\.com/a/core/port\.Model$`}, names)
	if len(got) != 1 || got[0] != `example\.com/a/core/port\.Model$` {
		t.Errorf("unmatched patterns %v, want only the pattern of the missing package", got)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
