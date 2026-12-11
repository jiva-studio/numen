//go:build linux && cgo && !gtk3 && !android && !server && !purego

package desktophost

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>

static void disable_overlay_scrolling(void) {
	GtkSettings *settings = gtk_settings_get_default();
	if (settings != NULL) {
		g_object_set(settings, "gtk-overlay-scrolling", FALSE, NULL);
	}
}
*/
import "C"

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// DisableOverlayScrollbars switches the scroll bars of the webview to classic ones when WebKit draws
// the page without compositing. In that mode WebKit paints overlay scroll bars after the whole page,
// over popups, menus and dialogs; classic scroll bars are painted in page order.
func DisableOverlayScrollbars(app *application.App) {
	if !isRenderingWithoutCompositing(os.LookupEnv) {
		return
	}
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		application.InvokeAsync(func() { C.disable_overlay_scrolling() })
	})
}

// isRenderingWithoutCompositing matches the check of WebKitGTK: a WEBKIT_DISABLE_DMABUF_RENDERER set to
// anything but "0" leaves the webview without hardware acceleration, so nothing is composited.
func isRenderingWithoutCompositing(lookup func(string) (string, bool)) bool {
	value, isSet := lookup(dmabufEnv)
	return isSet && value != "0"
}
