package container

import (
	"testing"

	machineadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
)

func openPluginRoles(tb testing.TB, target string, dirs ...string) *testPluginRoles {
	tb.Helper()
	host := newTestPluginRoles(GetClock(NewResources()), target, dirs...)
	err := InitializePluginRoles("", NewResources(), host.hostManagement, host.hostSupervision, func(error) {})
	if err != nil {
		tb.Logf("discover plugins: %v", err)
	}
	return host
}

type testPluginRoles struct {
	Management      *plugin.Management
	Supervision     *plugin.Supervision
	hostManagement  *PluginManagement
	hostSupervision *PluginSupervision
}

func newTestPluginRoles(clock plugin.Clock, target string, dirs ...string) *testPluginRoles {
	management, supervision := plugin.NewRoles(clock, machineadapter.GetStore(), target, dirs...)
	host := &testPluginRoles{Management: management, Supervision: supervision}
	host.hostManagement, host.hostSupervision = NewPluginRolesFrom(management, supervision)
	return host
}

func (r *testPluginRoles) roles() (*PluginManagement, *PluginSupervision) {
	return r.hostManagement, r.hostSupervision
}
