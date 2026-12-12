//go:build !(linux && cgo && !gtk3 && !android && !server && !purego)

package desktophost

import "testing"

func TestDisableOverlayScrollbarsStub(t *testing.T) {
	DisableOverlayScrollbars(nil)
}
