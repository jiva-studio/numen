package container

import (
	"testing"

	machineadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/hostroles"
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
	Management      *hostroles.Management
	Supervision     *hostroles.Supervision
	hostManagement  *PluginManagement
	hostSupervision *PluginSupervision
}

func newTestPluginRoles(clock hostroles.Clock, target string, dirs ...string) *testPluginRoles {
	management, supervision := hostroles.New(clock, machineadapter.GetStore(), target, dirs...)
	host := &testPluginRoles{Management: management, Supervision: supervision}
	host.hostManagement, host.hostSupervision = NewPluginRolesFrom(management, supervision)
	return host
}

func (r *testPluginRoles) roles() (*PluginManagement, *PluginSupervision) {
	return r.hostManagement, r.hostSupervision
}
