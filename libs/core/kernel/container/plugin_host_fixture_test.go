package container

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/indexfolder"
)

func newPluginHost(t *testing.T, target string, dirs ...string) *TestPlugins {
	t.Helper()
	res := NewResources()
	management, supervision := NewPluginRoles(GetClock(res), target, dirs...)
	OpenPluginAccount(res, management, supervision).Follow(t.Context())
	if err := InitializePluginRoles("", res, management, supervision, func(error) {}); err != nil {
		t.Fatal(err)
	}
	execution, preferences, endpoints := CreatePluginHost(management, supervision)
	return &TestPlugins{Execution: execution, Preferences: preferences, Endpoints: endpoints}
}

func prepareIndexPath(c vaultwiring.Parts) (string, error) { return indexfolder.Prepare(c.IndexPath) }
