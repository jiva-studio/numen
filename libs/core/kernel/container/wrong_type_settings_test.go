package container_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
)

const importerID = "md.numen.tools.media.importer"

// importerManifest declares two text settings, a number, and a
// switch, the way the importer plugin declares its settings.
const importerManifest = `{
	"id": "md.numen.tools.media.importer", "name": "Importer", "version": "1.0.0",
	"capabilities": [], "targets": ["desktop.notes"],
	"backend": {"entrypoint": "bin/x"},
	"settings": [
		{"key": "ytDlp", "type": "string", "title": "yt-dlp", "default": ""},
		{"key": "ffmpeg", "type": "string", "title": "ffmpeg", "default": ""},
		{"key": "retries", "type": "number", "title": "Retries", "default": 3},
		{"key": "verbose", "type": "boolean", "title": "Verbose", "default": false}
	]
}`

func installationWith(t *testing.T, content string) (container.TestInstallation, string) {
	t.Helper()
	return installationIn(t, "desktop.notes", content)
}

func installationIn(t *testing.T, target, content string) (container.TestInstallation, string) {
	t.Helper()
	plugins := t.TempDir()
	dir := filepath.Join(plugins, importerID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(importerManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	host := pluginhost.New(t, testsupport.GetMachine(), target, plugins)
	if err := host.Management.Discovery.Discover(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return container.NewTestInstallation(container.Config{
		Paths: container.Paths{SettingsPath: path},
	}, container.AdaptTestPlugins(host.Management, host.Supervision)), path
}

func countNotices(notices []settings.Notice, words ...string) int {
	count := 0
	for _, notice := range settingsadapter.ListNoticeTexts(notices) {
		found := true
		for _, word := range words {
			found = found && strings.Contains(notice, word)
		}
		if found {
			count++
		}
	}
	return count
}

func TestAnObjectWhereAPluginDeclaresTextIsDroppedAndTheFileReads(t *testing.T) {
	t.Parallel()
	cfg, _ := installationWith(t, `{"`+importerID+`":{"ytDlp":{"environment":{"A":"b"}},"retries":5}}`)
	got, err := cfg.Settings()
	if err != nil {
		t.Fatalf("the read stops: %v", err)
	}
	owner := settingsadapter.NewValues(&got).GetOwner(importerID)
	if _, found := owner["ytDlp"]; found || owner["retries"] != 5.0 {
		t.Errorf("the object of the plugin is %v", owner)
	}
	if len(got.Header.Notices) != 1 || countNotices(got.Header.Notices, importerID+".ytDlp", "wrong type") != 1 {
		t.Errorf("the notices are %q", got.Header.Notices)
	}
}

func TestTheSettingsOfAPluginOfAnotherApplicationAreLeftOutWithoutANotice(t *testing.T) {
	cfg, _ := installationIn(t, "desktop.cards", `{"`+importerID+`":{"retries":5},"org.example.missing":{"retries":5}}`)
	got, err := cfg.Settings()
	if err != nil {
		t.Fatalf("the read stops: %v", err)
	}
	if owner := settingsadapter.NewValues(&got).GetOwner(importerID); len(owner) != 0 {
		t.Errorf("the object of the plugin is %v", owner)
	}
	if len(got.Header.Notices) != 1 || countNotices(got.Header.Notices, "org.example.missing") != 1 {
		t.Errorf("the notices are %q", got.Header.Notices)
	}
}
