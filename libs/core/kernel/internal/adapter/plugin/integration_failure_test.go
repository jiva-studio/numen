package plugin_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/hostroles"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const failingPluginID = "org.example.sample"

func failLaunching(_ context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
	return nil, nil, errors.New("exec format error")
}

func getFailure(supervision *hostroles.Supervision, id string) *plugindomain.HealthItem {
	for _, item := range supervision.Health.ListItems() {
		if item.PluginID == id && item.Key == plugindomain.HealthKeyStart {
			return &item
		}
	}
	return nil
}

func TestAPluginWhoseStartFailedIsListedWithItsReason(t *testing.T) {
	host := newDiscoveredHost(t)
	var procs []*os.Process
	host.Supervision.Processes.SetLauncher(launchAnsweringPing(t, manifest.ProtocolVersion+1, &procs))

	if got := getFailure(host.Supervision, failingPluginID); got != nil {
		t.Fatalf("failure before any start = %+v, want none", got)
	}
	if _, err := host.Management.Activation.EnsureActive(t.Context(), failingPluginID, getTestHolder()); !errors.Is(err, manifest.ErrUnsupportedProtocol) {
		t.Fatalf("EnsureActive() = %v, want %v", err, manifest.ErrUnsupportedProtocol)
	}

	got := getFailure(host.Supervision, failingPluginID)
	if got == nil {
		t.Fatal("a plugin on an unsupported protocol is listed without a failure")
	}
	if got.Severity != plugindomain.HealthError || got.Detail == "" {
		t.Fatalf("failure = %+v, want an error with the cause as its detail", got)
	}
	if strings.Contains(got.Detail, "\n\n") {
		t.Fatalf("detail = %q, want the cause alone for a launch without stderr", got.Detail)
	}
	if want := lifecycle.DescribeFailure(manifest.ErrUnsupportedProtocol); got.Text != want {
		t.Fatalf("reason = %q, want %q", got.Text, want)
	}
	if got.Action == nil || got.Action.Command != plugindomain.AppCommandOpenSettings || got.Action.Values[plugindomain.OpenSettingsPlugin] != failingPluginID {
		t.Fatalf("action = %+v, want the settings of the plugin", got.Action)
	}
}

func TestRetryStartsAFailedPluginAndTellsItRecovered(t *testing.T) {
	host := newDiscoveredHost(t)
	var procs []*os.Process
	host.Supervision.Processes.SetLauncher(launchAnsweringPing(t, manifest.ProtocolVersion+1, &procs))
	var recovered []string
	host.Supervision.Failures.SetOnFailureCleared(func(id string) { recovered = append(recovered, id) })
	if _, err := host.Management.Activation.EnsureActive(t.Context(), failingPluginID, getTestHolder()); err == nil {
		t.Fatal("expected the first start to fail")
	}

	host.Supervision.Processes.SetLauncher(launchAnsweringPing(t, manifest.ProtocolVersion, &procs))
	failure, err := host.Management.Retry.RetryPlugin(t.Context(), failingPluginID)
	if err != nil || failure != nil {
		t.Fatalf("RetryPlugin() = %+v, %v, want the plugin started", failure, err)
	}

	if got := getFailure(host.Supervision, failingPluginID); got != nil {
		t.Fatalf("failure after a good retry = %+v, want none", got)
	}
	if status, _ := host.Management.Registry.GetPluginStatus(failingPluginID); !status.IsActive {
		t.Fatal("the retried plugin is not running")
	}
	if len(recovered) != 1 || recovered[0] != failingPluginID {
		t.Fatalf("recovered = %v, want one report of %s", recovered, failingPluginID)
	}
}

func TestARetryThatFailsAgainAnswersTheReason(t *testing.T) {
	host := newDiscoveredHost(t)
	host.Supervision.Processes.SetLauncher(failLaunching)
	failure, err := host.Management.Retry.RetryPlugin(t.Context(), failingPluginID)
	if err != nil {
		t.Fatalf("RetryPlugin() error = %v", err)
	}
	if failure == nil || failure.Reason != lifecycle.DescribeFailure(errors.New("launch plugin org.example.sample: exec format error")) {
		t.Fatalf("failure = %+v, want the reason the start failed for", failure)
	}
	if failure.Detail != "launch plugin org.example.sample: exec format error" {
		t.Fatalf("failure detail = %q, want the launch error", failure.Detail)
	}
	if got := getFailure(host.Supervision, failingPluginID); got == nil || got.Text != failure.Reason || got.Detail != failure.Detail {
		t.Fatalf("listed failure = %+v, want %+v", got, failure)
	}
	if items := host.Supervision.Health.ListItems(); len(items) != 1 {
		t.Fatalf("health items = %+v, want the one start item", items)
	}
}

func TestTheReasonOfAFailedStartIsListedUntilAStartSucceeds(t *testing.T) {
	host := newDiscoveredHost(t)
	var procs []*os.Process
	host.Supervision.Processes.SetLauncher(failLaunching)
	if _, err := host.Management.Activation.EnsureActive(t.Context(), failingPluginID, getTestHolder()); err == nil {
		t.Fatal("expected the first start to fail")
	}
	if got := getFailure(host.Supervision, failingPluginID); got == nil {
		t.Fatal("the failed start is listed without its reason")
	}
	var recovered []string
	host.Supervision.Failures.SetOnFailureCleared(func(id string) { recovered = append(recovered, id) })

	host.Supervision.Processes.SetLauncher(launchAnsweringPing(t, manifest.ProtocolVersion, &procs))
	if _, err := host.Management.Activation.EnsureActive(t.Context(), failingPluginID, getTestHolder()); err != nil {
		t.Fatalf("EnsureActive() on the next use = %v, want the plugin started", err)
	}

	if got := getFailure(host.Supervision, failingPluginID); got != nil {
		t.Fatalf("failure after a start that succeeded = %+v, want none", got)
	}
	if len(recovered) != 1 || recovered[0] != failingPluginID {
		t.Fatalf("recovered = %v, want one report of %s", recovered, failingPluginID)
	}
}

func TestRetryOfAPluginTheHostDoesNotKnowIsNotInstalled(t *testing.T) {
	host := newDiscoveredHost(t)

	_, err := host.Management.Retry.RetryPlugin(t.Context(), "md.numen.missing")

	var unavailable *plugindomain.UnavailableError
	if !errors.As(err, &unavailable) || unavailable.Reason != plugindomain.NotInstalled {
		t.Fatalf("RetryPlugin() = %v, want a plugin that is not installed", err)
	}
}

func TestEnablingAFailedPluginTellsItRecovered(t *testing.T) {
	host := newDiscoveredHost(t)
	host.Supervision.Processes.SetLauncher(failLaunching)
	if _, err := host.Management.Retry.RetryPlugin(t.Context(), failingPluginID); err != nil {
		t.Fatalf("RetryPlugin() error = %v", err)
	}
	var recovered []string
	host.Supervision.Failures.SetOnFailureCleared(func(id string) { recovered = append(recovered, id) })

	if err := setEnabled(t.Context(), host, failingPluginID, true); err != nil {
		t.Fatalf("SetPluginEnabled() error = %v", err)
	}

	if len(recovered) != 1 || recovered[0] != failingPluginID {
		t.Fatalf("recovered = %v, want one report of %s", recovered, failingPluginID)
	}
	if got := getFailure(host.Supervision, failingPluginID); got != nil {
		t.Fatalf("failure after enabling = %+v, want none", got)
	}
}

func TestAFailureIsDescribedInWordsAPersonReads(t *testing.T) {
	cases := []struct {
		name  string
		cause error
		want  string
	}{
		{"an unsupported protocol", manifest.ErrUnsupportedProtocol, "Unsupported plugin protocol. Update the plugin or Numen"},
		{"a handshake that never came", transport.ErrHandshakeTimeout, "Timed out while starting"},
		{"anything else", errors.New("exec format error"), "Failed to start"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := lifecycle.DescribeFailure(tc.cause); got != tc.want {
				t.Fatalf("describeFailure() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDisablingAFailedPluginClearsItsFailure(t *testing.T) {
	host := newDiscoveredHost(t)
	host.Supervision.Processes.SetLauncher(failLaunching)
	if _, err := host.Management.Retry.RetryPlugin(t.Context(), failingPluginID); err != nil {
		t.Fatalf("RetryPlugin() error = %v", err)
	}
	var cleared []string
	host.Supervision.Failures.SetOnFailureCleared(func(id string) { cleared = append(cleared, id) })

	if err := setEnabled(t.Context(), host, failingPluginID, false); err != nil {
		t.Fatalf("SetPluginEnabled() error = %v", err)
	}

	if len(cleared) != 1 || cleared[0] != failingPluginID {
		t.Fatalf("cleared = %v, want one report of %s", cleared, failingPluginID)
	}
	if got := getFailure(host.Supervision, failingPluginID); got != nil {
		t.Fatalf("failure after disabling = %+v, want none", got)
	}
}

func createPluginRootInPackage(t *testing.T) string {
	t.Helper()
	dir := "stderr-plugin-" + rand.Text()
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	root, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func copyTestBinary(t *testing.T, to string) {
	t.Helper()
	from, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func newHostOfAPluginWritingToStderr(t *testing.T) (*pluginhost.Host, string) {
	t.Helper()
	root := createPluginRootInPackage(t)
	wiretest.CreateTestPluginTree(t, root)
	binary := filepath.Join(root, "sample", "bin", "sample")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	copyTestBinary(t, binary)
	return newDiscoveredHostAt(t, testsupport.GetMachine(), root), binary
}

const handshakeFailurePrefix = "handshake plugin " + failingPluginID + ": "

func TestAPluginThatFailedToStartShowsTheLinesItWroteToStderr(t *testing.T) {
	host, binary := newHostOfAPluginWritingToStderr(t)
	writeHook(t, binary, stderrLinesHook, "loading model kestrel-small\nerror: model file kestrel-small.bin is missing\n")

	_, err := host.Management.Activation.EnsureActive(t.Context(), failingPluginID, getTestHolder())
	if err == nil {
		t.Fatal("EnsureActive() of a plugin that exits before its ready line succeeded")
	}
	if strings.Contains(err.Error(), "kestrel") {
		t.Fatalf("EnsureActive() = %q, want the error without the lines of stderr", err)
	}

	got := getFailure(host.Supervision, failingPluginID)
	if got == nil {
		t.Fatal("the failed start is not listed")
	}
	if got.Text != "Failed to start" {
		t.Fatalf("reason = %q, want %q", got.Text, "Failed to start")
	}
	if !strings.HasPrefix(got.Detail, handshakeFailurePrefix) {
		t.Fatalf("detail = %q, want it to start with the handshake error", got.Detail)
	}
	if want := "\n\nloading model kestrel-small\nerror: model file kestrel-small.bin is missing"; !strings.HasSuffix(got.Detail, want) {
		t.Fatalf("detail = %q, want it to end with %q", got.Detail, want)
	}
}

func TestTheDetailsOfAFailedStartKeepOnlyTheLastTenLines(t *testing.T) {
	host, binary := newHostOfAPluginWritingToStderr(t)
	var lines []string
	for step := 1; step <= 12; step++ {
		lines = append(lines, fmt.Sprintf("step-%02d", step))
	}
	writeHook(t, binary, stderrLinesHook, strings.Join(lines, "\n"))

	if _, err := host.Management.Activation.EnsureActive(t.Context(), failingPluginID, getTestHolder()); err == nil {
		t.Fatal("EnsureActive() of a plugin that exits before its ready line succeeded")
	}

	got := getFailure(host.Supervision, failingPluginID)
	if got == nil {
		t.Fatal("the failed start is not listed")
	}
	if want := "\n\n" + strings.Join(lines[2:], "\n"); !strings.HasSuffix(got.Detail, want) {
		t.Fatalf("detail = %q, want it to end with %q", got.Detail, want)
	}
	if strings.Contains(got.Detail, "step-01") || strings.Contains(got.Detail, "step-02") {
		t.Fatalf("detail = %q, want no step-01 and no step-02", got.Detail)
	}
}

func TestAnotherStartOfAFailedPluginDropsTheLinesOfTheLastOne(t *testing.T) {
	host, binary := newHostOfAPluginWritingToStderr(t)
	writeHook(t, binary, stderrLinesHook, "loading model kestrel-small")
	if _, err := host.Management.Activation.EnsureActive(t.Context(), failingPluginID, getTestHolder()); err == nil {
		t.Fatal("EnsureActive() of a plugin that exits before its ready line succeeded")
	}

	writeHook(t, binary, stderrLinesHook, "error: port 7311 is taken")
	failure, err := host.Management.Retry.RetryPlugin(t.Context(), failingPluginID)
	if err != nil || failure == nil {
		t.Fatalf("RetryPlugin() = %+v, %v, want the failure of the second start", failure, err)
	}
	if !strings.HasSuffix(failure.Detail, "\n\nerror: port 7311 is taken") || strings.Contains(failure.Detail, "kestrel") {
		t.Fatalf("detail after the retry = %q, want the line of the second start alone", failure.Detail)
	}
	if got := getFailure(host.Supervision, failingPluginID); got == nil || got.Detail != failure.Detail {
		t.Fatalf("listed failure = %+v, want the detail %q", got, failure.Detail)
	}

	writeHook(t, binary, stderrLinesHook, "")
	failure, err = host.Management.Retry.RetryPlugin(t.Context(), failingPluginID)
	if err != nil || failure == nil {
		t.Fatalf("RetryPlugin() = %+v, %v, want the failure of the third start", failure, err)
	}
	if !strings.HasPrefix(failure.Detail, handshakeFailurePrefix) || strings.Contains(failure.Detail, "\n") {
		t.Fatalf("detail of a start that wrote nothing = %q, want the handshake error alone", failure.Detail)
	}
}
