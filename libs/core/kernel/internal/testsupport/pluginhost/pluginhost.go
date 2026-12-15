// Package pluginhost opens a plugin host the way the container does, and hands out its roles for a test that needs
// more than the capabilities the container lends.
package pluginhost

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	machineadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/hostroles"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
)

// Open returns a plugin host for the target that has discovered the plugins in dirs.
func Open(tb testing.TB, target string, dirs ...string) *Host {
	tb.Helper()
	host := New(container.GetClock(container.NewResources()), target, dirs...)
	management, processes := host.Roles()
	err := container.InitializePluginRoles("", container.NewResources(), management, processes, func(error) {})
	if err != nil {
		tb.Logf("discover plugins: %v", err)
	}
	return host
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

// Host holds the two roles exercised by plugin integration tests, and the same roles as the container takes them.
type Host struct {
	Management      *hostroles.Management
	Supervision     *hostroles.Supervision
	hostManagement  *container.PluginManagement
	hostSupervision *container.PluginSupervision
}

// New returns a plugin host for the target that reads its plugins from dirs and has discovered none yet.
func New(clock hostroles.Clock, target string, dirs ...string) *Host {
	management, processes := hostroles.New(clock, machineadapter.GetStore(), target, dirs...)
	host := &Host{Management: management, Supervision: processes}
	host.hostManagement, host.hostSupervision = container.NewPluginRolesFrom(management, processes)
	return host
}

// Roles returns the roles of the host as the container takes them.
func (h *Host) Roles() (*container.PluginManagement, *container.PluginSupervision) {
	return h.hostManagement, h.hostSupervision
}
