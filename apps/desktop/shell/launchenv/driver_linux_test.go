//go:build linux

package launchenv

import (
	"os"
	"testing"
)

// A driver is loaded when the kernel lists its module under /sys/module, and not otherwise.
func TestTheDriverCheckAgreesWithTheKernelModules(t *testing.T) {
	modules, err := os.ReadDir("/sys/module")
	if err != nil || len(modules) == 0 {
		t.Skip("this kernel lists no modules under /sys/module")
	}
	if loaded := modules[0].Name(); !isDriverLoaded(loaded) {
		t.Errorf("%s is listed under /sys/module but is not loaded", loaded)
	}
	if isDriverLoaded("numen_no_such_driver") {
		t.Error("a driver the kernel does not list is loaded")
	}
}
