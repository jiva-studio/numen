package plugin_test

import (
	"context"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/toolbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

// titledReadTool lists one tool that only reads, titled with the text it was made with.
type titledReadTool struct {
	numenv1connect.UnimplementedPluginToolServiceHandler
	title string
}

func (a titledReadTool) ListTools(
	context.Context, *connect.Request[v1.ListToolsRequest],
) (*connect.Response[v1.ListToolsResponse], error) {
	tool := &v1.PluginTool{Name: lazyToolName, Title: a.title, Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}
	return connect.NewResponse(&v1.ListToolsResponse{Tools: []*v1.PluginTool{tool}}), nil
}

func serveTitledReadTool(title string) func(map[string]string) (http.Handler, error) {
	return func(map[string]string) (http.Handler, error) {
		mux := http.NewServeMux()
		mux.Handle(numenv1connect.NewPluginLifecycleServiceHandler(&configured{}))
		mux.Handle(numenv1connect.NewPluginToolServiceHandler(titledReadTool{title: title}))
		return mux, nil
	}
}

// listBuiltInToolTitles opens a plugin host of the build over the cache folder, as an app does at start, registers the
// built-in tools plugin with a backend that titles its tool with title, and returns the titles of the tools listed.
func listBuiltInToolTitles(t *testing.T, build, cacheRoot, title string) []string {
	t.Helper()
	management, supervision, err := container.OpenPluginRoles(container.NewResources(), container.PluginHostRequest{
		Target: "desktop.notes", Report: func(error) {}, Clock: testsupport.GetMachine(), Build: build,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	supervision.Storage.SetStorageRoots(cacheRoot, "")
	registerBuiltIn(t, management, newBuiltInManifest(firstBuiltInID), serveTitledReadTool(title))
	listings := toolbridge.Listings{Configs: management.Config, Files: supervision.Storage, Revision: func() string { return "r1" }}
	catalog := toolbridge.NewCatalog(management.Activation, toolsInfoHost{pluginID: firstBuiltInID}, listings, testsupport.NewClock(), io.Discard)
	var titles []string
	for _, one := range catalog.ListTools(t.Context(), lazyCaller) {
		titles = append(titles, one.GetTitle())
	}
	return titles
}

func TestTheToolsOfABuiltInPluginAreListedAgainInANewBuild(t *testing.T) {
	for _, tc := range []struct {
		name, nextBuild string
		want            []string
	}{
		{name: "the same build reads the kept listing", nextBuild: "512106", want: []string{"before the update"}},
		{name: "a new build asks the plugin", nextBuild: "512107", want: []string{"after the update"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cacheRoot := t.TempDir()
			if got := listBuiltInToolTitles(t, "512106", cacheRoot, "before the update"); !slices.Equal(got, []string{"before the update"}) {
				t.Fatalf("the first listing gave %v", got)
			}

			got := listBuiltInToolTitles(t, tc.nextBuild, cacheRoot, "after the update")

			if !slices.Equal(got, tc.want) {
				t.Errorf("build %s listed %v, want %v", tc.nextBuild, got, tc.want)
			}
		})
	}
}
