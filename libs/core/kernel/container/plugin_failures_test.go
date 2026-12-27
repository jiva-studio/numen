package container

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const sampleManifest = `{
	"id": "md.numen.sample",
	"name": "Sample",
	"version": "1.0.0",
	"capabilities": [],
	"targets": ["desktop.notes"],
	"permissions": ["vault:read"],
	"services": ["md.numen.sample.SampleService"], "backend": {"entrypoint": "bin/sample"}
}`

func newFailingConfig(t *testing.T) TestInstallation {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "sample")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(sampleManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	host := openPluginRoles(t, "desktop.notes", root)
	host.Supervision.Processes.SetLauncher(func(context.Context, manifest.DiscoveredPlugin, int, string) (*os.Process, io.ReadCloser, error) {
		return nil, nil, errors.New("exec format error")
	})
	return NewTestInstallation(Config{}, AdaptTestPlugins(host.Management, host.Supervision))
}

func TestAFailedPluginIsItsStartItemUntilItIsEnabledAgain(t *testing.T) {
	t.Parallel()
	cfg := newFailingConfig(t)

	failure, err := cfg.Execution.Runtime.RetryPlugin(t.Context(), "md.numen.sample")
	if err != nil || failure == nil {
		t.Fatalf("retry = %+v, %v, want the plugin to fail again", failure, err)
	}

	list := cfg.Execution.Health.ListItems()
	if len(list) != 1 || list[0].PluginID != "md.numen.sample" || list[0].Key != plugin.HealthKeyStart || list[0].Text != failure.Reason {
		t.Fatalf("items = %+v, want the start item of md.numen.sample with %q", list, failure.Reason)
	}

	if err := cfg.Preferences.ApplySetting(t.Context(), "md.numen.sample", "enabled", true); err != nil {
		t.Fatal(err)
	}
	if list := cfg.Execution.Health.ListItems(); len(list) != 0 {
		t.Fatalf("items after recovery = %+v, want none", list)
	}
}

func TestAnInstallationWithNoPluginHostRetriesNothing(t *testing.T) {
	t.Parallel()
	cfg := NewTestInstallation(Config{}, nil)

	_, err := cfg.Execution.Runtime.RetryPlugin(t.Context(), "md.numen.sample")

	var unavailable *plugin.UnavailableError
	if !errors.As(err, &unavailable) || unavailable.Reason != plugin.NotInstalled {
		t.Fatalf("retry = %v, want a plugin that is not installed", err)
	}
}

func TestGetPluginNameReadsTheManifest(t *testing.T) {
	t.Parallel()
	cfg := newFailingConfig(t)

	if got := getPluginNames(cfg.Execution.Runtime.Resolver)("md.numen.sample"); got != "Sample" {
		t.Errorf("getPluginName(md.numen.sample) = %q, want Sample", got)
	}
	if got := getPluginNames(cfg.Execution.Runtime.Resolver)("md.numen.absent"); got != "md.numen.absent" {
		t.Errorf("getPluginName(md.numen.absent) = %q, want the id", got)
	}
}
