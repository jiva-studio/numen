package plugin_test

import (
	"fmt"
	"os"
	"testing"
)

const stderrLinesVariable = "NUMEN_TEST_STDERR_LINES"

// TestMain makes the test binary a plugin when the host starts it with NUMEN_TEST_STDERR_LINES: it writes the
// value to stderr and exits without a ready line.
func TestMain(m *testing.M) {
	if lines, isPlugin := os.LookupEnv(stderrLinesVariable); isPlugin {
		if _, err := fmt.Fprint(os.Stderr, lines); err != nil {
			os.Exit(2)
		}
		os.Exit(1)
	}
	os.Exit(m.Run())
}
