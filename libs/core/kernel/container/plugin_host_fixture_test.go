package container

import (
	"context"
	"testing"
)

func newPluginHost(t *testing.T, target string, dirs ...string) *TestPlugins {
	t.Helper()
	management, supervision, err := OpenPluginRoles(NewResources(), PluginHostRequest{
		Target: target, Dirs: dirs, Report: func(error) {},
		OnAccount: func(follow func(context.Context)) { follow(t.Context()) },
	})
	if err != nil {
		t.Fatal(err)
	}
	execution, preferences, endpoints := CreatePluginHost(management, supervision)
	return &TestPlugins{Execution: execution, Preferences: preferences, Endpoints: endpoints}
}
