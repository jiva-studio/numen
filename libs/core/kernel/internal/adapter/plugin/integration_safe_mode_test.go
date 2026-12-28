package plugin_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/shared/protocol"
)

func TestHostSafeMode(t *testing.T) {
	tmp := t.TempDir()
	pDir := filepath.Join(tmp, "sample")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "org.example.sample",
		"name": "Sample",
		"version": "1.0.0",
		"capabilities": ["search.source"],
		"targets": ["desktop.notes"],
		"contributes": {
			"handles": [{"purpose": "text-provider", "contentTypes": ["application/pdf"]}]
		},
		"permissions": ["vault:read"],
		"backend": {"entrypoint": "bin/sample"}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	management := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes", tmp).Management
	management.Teardown.SetSafeMode(true)

	if !management.Mode.IsSafeMode() {
		t.Fatal("expected IsSafeMode to report true")
	}

	if err := management.Discovery.Discover(); err != nil {
		t.Fatalf("Discover failed: %v", err)
	}

	if plugins := management.Registry.ListPlugins(); len(plugins) != 0 {
		t.Fatalf("expected 0 plugins in safe mode, got %d", len(plugins))
	}

	if _, ok := management.Registry.GetPlugin("org.example.sample"); ok {
		t.Fatal("expected GetPlugin to report false in safe mode")
	}

	if _, ok := management.Registry.FindPluginByCapability("search.source"); ok {
		t.Fatal("expected FindPluginByCapability to report false in safe mode")
	}

	ctx := t.Context()
	if _, err := management.Activation.EnsureActive(ctx, "org.example.sample", getTestHolder()); !errors.Is(err, plugin.ErrSafeMode) {
		t.Fatalf("expected ErrSafeMode, got %v", err)
	}

	activated, err := management.Events.TriggerEvent(ctx, protocol.GetIndexChangedEvent("v-1"))
	if err != nil {
		t.Fatalf("TriggerEvent error: %v", err)
	}
	if len(activated) != 0 {
		t.Fatalf("expected 0 activations in safe mode, got %d", len(activated))
	}
}

func TestEnteringSafeModeStopsRunningPlugins(t *testing.T) {
	host, exited := newRunningHost(t)

	host.Management.Teardown.SetSafeMode(true)

	waitForProcessExit(t, exited)
	if state := supervisorOf(host.Management, "org.example.sample").GetState(); state != lifecycle.StateDormant {
		t.Fatalf("expected StateDormant, got %v", state)
	}
}
