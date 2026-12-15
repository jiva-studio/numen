package plugin_test

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type revokedVersions map[string]string

func (r revokedVersions) FindRevocation(pluginID, version string) (string, bool) {
	for _, key := range []string{pluginID + "@" + version, pluginID + "@*"} {
		if reason, ok := r[key]; ok {
			return reason, true
		}
	}
	return "", false
}

func newPdfReaderHost(t *testing.T, version string) *pluginhost.Host {
	t.Helper()
	host := pluginhost.New(testsupport.GetMachine(), "desktop.editor")
	setPlugin(host.Management, "org.example.pdf", manifest.DiscoveredPlugin{Manifest: manifest.Manifest{
		ID: "org.example.pdf", Name: "PDF Reader", Version: version,
		Capabilities: manifest.Capabilities{"org.example.pdf.render"},
		Backend:      manifest.Backend{Entrypoint: "bin/plugin"},
	}})
	return host
}

func TestARevokedVersionIsDisabledWhateverItsSettingsSay(t *testing.T) {
	cases := []struct {
		name      string
		revoked   revokedVersions
		isRevoked bool
	}{
		{"the installed version", revokedVersions{"org.example.pdf@1.0.0": "Sends opened books to a third-party server"}, true},
		{"every version", revokedVersions{"org.example.pdf@*": "Withdrawn by the author"}, true},
		{"another version", revokedVersions{"org.example.pdf@2.0.0": "Sends opened books to a third-party server"}, false},
	}
	for _, one := range cases {
		t.Run(one.name, func(t *testing.T) {
			host := newPdfReaderHost(t, "1.0.0")
			host.Management.Revocations.Replace(one.revoked)
			if err := setEnabled(t.Context(), host, "org.example.pdf", true); err != nil {
				t.Fatal(err)
			}

			if got := host.Management.Registry.IsPluginEnabled("org.example.pdf"); got == one.isRevoked {
				t.Errorf("IsPluginEnabled = %v with the revocations %v", got, one.revoked)
			}
			_, err := host.Management.Registry.ResolveCapability("org.example.pdf.render")
			if one.isRevoked != (err != nil) {
				t.Errorf("ResolveCapability = %v with the revocations %v", err, one.revoked)
			}
			isListed := slices.Contains(host.Management.Registry.ListRevokedPlugins(), "org.example.pdf")
			if isListed != one.isRevoked {
				t.Errorf("ListRevokedPlugins lists PDF Reader: %v, want %v", isListed, one.isRevoked)
			}
		})
	}
}

func TestARevokedVersionIsNotStarted(t *testing.T) {
	host := newPdfReaderHost(t, "1.0.0")
	host.Management.Revocations.Replace(revokedVersions{"org.example.pdf@1.0.0": "Sends opened books to a third-party server"})
	var started atomic.Int32
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, nil))

	_, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.pdf", getTestHolder())

	var missing *plugindomain.UnavailableError
	if !errors.As(err, &missing) || missing.Reason != plugindomain.Disabled {
		t.Errorf("EnsureActive = %v, want the plugin disabled", err)
	}
	if got := started.Load(); got != 0 {
		t.Errorf("the revoked plugin was launched %d times", got)
	}
}

func TestARunningPluginIsStoppedWhenItsVersionIsRevoked(t *testing.T) {
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)
	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)
	var started atomic.Int32
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, nil))
	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive before the revocation: %v", err)
	}
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), 50*time.Millisecond); err != nil {
			t.Error(err)
		}
	})

	host.Management.Revocations.Replace(revokedVersions{"org.example.sample@*": "Withdrawn by the author"})
	management, _ := host.Roles()
	if err := container.StopRevokedPlugins(t.Context(), management); err != nil {
		t.Fatalf("StopRevokedPlugins: %v", err)
	}

	if status, _ := host.Management.Registry.GetPluginStatus("org.example.sample"); status.IsActive {
		t.Error("the revoked plugin still runs")
	}
	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err == nil {
		t.Error("the revoked plugin was started again")
	}
	if got := started.Load(); got != 1 {
		t.Errorf("the plugin was launched %d times, want 1", got)
	}
}
