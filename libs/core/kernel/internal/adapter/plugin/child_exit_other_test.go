//go:build !windows

package plugin_test

import (
	"os"
	"testing"
)

func waitForExit(*testing.T, *os.Process) {
	// The executable of a running process can be deleted, so the folder of the plugin is removed either way.
}
