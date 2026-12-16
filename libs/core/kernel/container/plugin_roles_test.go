package container

import (
	"testing"
)

func openPluginRoles(tb testing.TB, target string, dirs ...string) *testPluginRoles {
	tb.Helper()
	management, supervision, err := OpenPluginRoles(NewResources(), PluginHostRequest{Target: target, Dirs: dirs, Report: func(error) {}})
	if err != nil {
		tb.Logf("discover plugins: %v", err)
	}
	return &testPluginRoles{Management: management, Supervision: supervision}
}

type testPluginRoles struct {
	Management  *PluginManagement
	Supervision *PluginSupervision
}
