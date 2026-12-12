//go:build !(linux && cgo && !gtk3 && !android && !server && !purego)

package desktophost

import "github.com/wailsapp/wails/v3/pkg/application"

// DisableOverlayScrollbars is a no-op where the webview is not WebKitGTK 6.
func DisableOverlayScrollbars(*application.App) {}
