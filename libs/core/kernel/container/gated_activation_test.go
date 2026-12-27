package container_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const ocrPlugin = "md.numen.engines.ocr"

type launchRecorder struct {
	mu       sync.Mutex
	launched []string
}

func (r *launchRecorder) launch(_ context.Context, p manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
	r.mu.Lock()
	r.launched = append(r.launched, p.Manifest.ID)
	r.mu.Unlock()
	return nil, nil, errors.New("no process in this test")
}

func (r *launchRecorder) listLaunchedPlugins() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.launched)
}

func openOCRInstallation(t *testing.T, settings string) (container.TestInstallation, *pluginhost.Host, *launchRecorder) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "plugins", "engines-ocr", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "engines-ocr"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "engines-ocr", "manifest.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	host := pluginhost.Open(t, "desktop.notes", root)
	recorder := &launchRecorder{}
	host.Supervision.Processes.SetLauncher(recorder.launch)
	cfg := container.NewTestInstallation(container.Config{Paths: container.Paths{SettingsPath: path}}, container.AdaptTestPlugins(host.Management, host.Supervision))
	selected, err := cfg.Settings()
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.SetSettings(t, selected)
	t.Cleanup(func() { container.UnsubscribeHost(cfg) })
	return cfg, host, recorder
}

func addPDF(t *testing.T, host *pluginhost.Host) error {
	t.Helper()
	host.Management.Events.EmitFilesChanged("vault-1", []domain.FileType{{Content: "application/pdf"}})
	return host.Management.Events.GetEventBus().Flush(t.Context())
}

func TestTheStoredRecognizeAutomaticallyDecidesWhetherAPDFStartsOCR(t *testing.T) {
	t.Parallel()
	cfg, host, recorder := openOCRInstallation(t, `{"`+ocrPlugin+`":{"recognizeAutomatically":false}}`)

	if err := addPDF(t, host); err != nil {
		t.Fatalf("a pdf added while Recognize automatically is off: %v", err)
	}
	if got := recorder.listLaunchedPlugins(); len(got) != 0 {
		t.Fatalf("started %v while Recognize automatically is off, want nothing", got)
	}

	if err := cfg.Preferences.ApplySetting(t.Context(), ocrPlugin, "recognizeAutomatically", true); err != nil {
		t.Fatal(err)
	}
	err := addPDF(t, host)

	if got := recorder.listLaunchedPlugins(); !slices.Equal(got, []string{ocrPlugin}) {
		t.Errorf("started %v after Recognize automatically was switched on (delivery: %v), want [%s]", got, err, ocrPlugin)
	}
}
