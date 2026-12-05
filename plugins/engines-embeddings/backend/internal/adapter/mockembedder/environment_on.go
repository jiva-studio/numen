//go:build numen_debug

package mockembedder

import (
	"os"
	"strconv"
	"time"
)

const (
	envLog      = "NUMEN_TEST_MOCK_EMBED_LOG"
	envHoldFile = "NUMEN_TEST_MOCK_EMBED_HOLD_FILE"
	envOpenHold = "NUMEN_TEST_MOCK_OPEN_HOLD_MS"
)

// GetOpenerFromEnvironment returns the opener the end-to-end tests set up through NUMEN_TEST_MOCK_EMBED_LOG,
// NUMEN_TEST_MOCK_EMBED_HOLD_FILE and NUMEN_TEST_MOCK_OPEN_HOLD_MS.
func GetOpenerFromEnvironment() Opener {
	return Opener{LogPath: os.Getenv(envLog), HoldFile: os.Getenv(envHoldFile), OpenHold: getOpenHold(os.Getenv(envOpenHold))}
}

func getOpenHold(milliseconds string) time.Duration {
	held, err := strconv.Atoi(milliseconds)
	if err != nil || held <= 0 {
		return 0
	}
	return time.Duration(held) * time.Millisecond
}
