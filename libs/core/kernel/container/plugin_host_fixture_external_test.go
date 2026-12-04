package container_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func newExternalPluginHost(t *testing.T, target string, dirs ...string) *container.TestPlugins {
	t.Helper()
	res := container.NewResources()
	management, supervision := container.NewPluginRoles(container.GetClock(res), target, dirs...)
	container.OpenPluginAccount(res, management, supervision).Follow(t.Context())
	execution, preferences, endpoints, err := container.NewPluginHost("", res, management, supervision, func(error) {})
	if err != nil {
		t.Fatal(err)
	}
	return &container.TestPlugins{Execution: execution, Preferences: preferences, Endpoints: endpoints}
}
