//go:build linux

package keychain

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsSessionBusReachableBranches(t *testing.T) {
	t.Run("non-autolaunch address is reachable without runtime bus", func(t *testing.T) {
		t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent/bus")
		t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
		if !isSessionBusReachable() {
			t.Fatal("isSessionBusReachable() = false, want true")
		}
	})

	t.Run("autolaunch address falls back to runtime dir", func(t *testing.T) {
		t.Setenv("DBUS_SESSION_BUS_ADDRESS", "autolaunch:")
		t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
		if isSessionBusReachable() {
			t.Fatal("isSessionBusReachable() = true for autolaunch without bus socket")
		}
	})

	t.Run("runtime dir with bus file is reachable", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "bus"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
		t.Setenv("XDG_RUNTIME_DIR", dir)
		if !isSessionBusReachable() {
			t.Fatal("isSessionBusReachable() = false when runtime bus exists")
		}
	})
}
