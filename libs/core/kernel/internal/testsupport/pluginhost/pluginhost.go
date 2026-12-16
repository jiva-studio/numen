// Package pluginhost opens a plugin host the way the container does, and hands out its roles for a test that needs
// more than the capabilities the container lends.
package pluginhost

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
)

// Open returns a plugin host for the target that has discovered the plugins in dirs.
func Open(tb testing.TB, target string, dirs ...string) *Host {
	tb.Helper()
	return New(tb, container.GetClock(container.NewResources()), target, dirs...)
}

// Roles presents the roles of a host as one value, for a test that gives a bridge the whole host.
type Roles struct {
	*plugin.Activation
	*plugin.Registry
	*plugin.Settings
	*plugin.ConfigPush
	*supervision.Failures
	*plugin.Events
	*plugin.Mode
	*plugin.ContentTypes
	*plugin.Discovery
	*supervision.Services
}

// Join presents the roles of host as one value.
func Join(host *Host) Roles {
	return Roles{
		Activation: host.Management.Activation, Registry: host.Management.Registry, Settings: host.Management.Settings, ConfigPush: host.Management.Config,
		Failures: host.Supervision.Failures, Events: host.Management.Events, Mode: host.Management.Mode, ContentTypes: host.Management.ContentTypes,
		Discovery: host.Management.Discovery, Services: host.Supervision.Services,
	}
}

// Host holds the two roles exercised by plugin integration tests.
type Host struct {
	Management  *container.PluginManagement
	Supervision *container.PluginSupervision
}

// New returns a plugin host for the target, opened on clock the way an application opens it, that has discovered the
// plugins in dirs.
func New(tb testing.TB, clock container.PluginClock, target string, dirs ...string) *Host {
	tb.Helper()
	management, supervision, err := container.OpenPluginRoles(container.NewResources(), container.PluginHostRequest{
		Target: target, Dirs: dirs, Report: func(error) {}, Clock: clock,
	})
	if err != nil {
		tb.Logf("discover plugins: %v", err)
	}
	return &Host{Management: management, Supervision: supervision}
}
