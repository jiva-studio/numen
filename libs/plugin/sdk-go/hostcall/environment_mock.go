//go:build numen_debug

package hostcall

import "os"

// RunModeMock is the run mode in which the plugin answers with mock engines instead of real ones.
const RunModeMock = "mock"

// IsMockRun reports whether the host started the plugin to run on mock engines.
func IsMockRun() bool {
	return os.Getenv(RunModeEnv) == RunModeMock
}
