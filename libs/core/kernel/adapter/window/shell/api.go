// Package shell serves a window that is a frame for the plugins of its target and has no domain of
// its own.
//
// It serves the window's pages, the tasks it displays, the themes it applies, the settings, the plugins of its
// target with the files of their frontends, and the calls for the services they serve. It provides the
// plugins with what the installation has: every vault registered, the reading of one into the index, and
// the notification that something moved.
package shell

import (
	"net/http"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/ensureindexed"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/windowlifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// API is what the page may ask of the window itself.
type API struct {
	Ensure          *ensureindexed.Ensure
	Runs            *ensureindexed.Runs
	Themes          numenv1connect.ThemeServiceHandler
	Settings        numenv1connect.SettingsServiceHandler
	Window          *windowlifecycle.Window
	Frontends       FrontendPlugins
	PluginServices  PluginServices
	ConnectionCalls numenv1connect.ConnectionCallServiceHandler
	Vaults          *registry.List
	ResolveLinks    *query.ResolveVaultLinks

	Changes ensureindexed.Changes
}

// PluginServices is where the calls for the services plugins serve are forwarded.
type PluginServices interface {
	http.Handler
	// CanServe reports whether an enabled plugin serves the service the path names.
	CanServe(urlPath string) bool
}

// NewWindow is the window named, over the list a build keeps of what it is doing.
func NewWindow(name string, tasks *run.Tasks) *windowlifecycle.Window {
	return &windowlifecycle.Window{Name: name, Tasks: tasks}
}
