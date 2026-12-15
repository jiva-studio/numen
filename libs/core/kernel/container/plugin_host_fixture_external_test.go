package container_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func newExternalPluginHost(t *testing.T, target string, dirs ...string) *container.TestPlugins {
	t.Helper()
	host, err := container.OpenPluginHost(container.NewResources(), container.PluginHostRequest{
		Target: target, Dirs: dirs, Report: func(error) {},
		OnAccount: func(follow func(context.Context)) { follow(t.Context()) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return &container.TestPlugins{Execution: host.Execution, Preferences: host.Preferences, Endpoints: host.Endpoints}
}
