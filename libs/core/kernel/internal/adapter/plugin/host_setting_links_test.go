package plugin_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func newLinkedHost(t *testing.T) *pluginhost.Host {
	t.Helper()
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "sample")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "md.numen.sample", "name": "Sample", "version": "1.0.0", "targets": ["desktop.notes"],
		"dependencies": [{"id": "small-weights", "kind": "dataset"}, {"id": "large-weights", "kind": "dataset"}],
		"settings": [
			{"key": "model", "type": "enum", "title": "Model", "default": "large", "options": [
				{"value": "large", "dependencies": ["large-weights"]},
				{"value": "small", "dependencies": ["small-weights"]}
			]},
			{"key": "url", "type": "string", "title": "URL", "default": "https://example.org", "when": {"setting": "model", "is": ["small"]}},
			{"key": "dictionary", "type": "file", "title": "Dictionary", "accept": [".txt"]}
		]
	}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes", tmp)
	if err := host.Management.Discovery.Discover(); err != nil {
		t.Fatal(err)
	}
	return host
}

// The plugin is launched with the weights of the selected model and receives
// the settings whose condition holds.
func TestRequirementsFollowTheModelSetting(t *testing.T) {
	host := newLinkedHost(t)
	getIDs := func() []string {
		return plugin.GetRequirementIDs(host.Management.Registry, "md.numen.sample")
	}
	if got := getIDs(); !slices.Equal(got, []string{"large-weights"}) {
		t.Errorf("requirements = %v, want the large weights", got)
	}
	if _, ok := host.Management.Settings.GetPluginSettings("md.numen.sample")["url"]; ok {
		t.Error("the url is passed while its condition fails")
	}

	if err := updateSetting(t.Context(), host, "md.numen.sample", "model", "small"); err != nil {
		t.Fatal(err)
	}
	if got := getIDs(); !slices.Equal(got, []string{"small-weights"}) {
		t.Errorf("requirements = %v, want the small weights", got)
	}
	if got := host.Management.Settings.GetPluginSettings("md.numen.sample")["url"]; got != "https://example.org" {
		t.Errorf("url = %v, want its default", got)
	}
}

// A file setting takes nothing, or a file with an extension it accepts.
func TestCheckPluginSettingAcceptsPathsOfItsType(t *testing.T) {
	host := newLinkedHost(t)
	tmp := t.TempDir()
	text := filepath.Join(tmp, "letters.txt")
	model := filepath.Join(tmp, "model.onnx")
	for _, name := range []string{text, model} {
		if err := os.WriteFile(name, []byte("a\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		key   string
		value any
		want  error
	}{
		{"dictionary", "", nil},
		{"dictionary", text, nil},
		{"dictionary", model, settingsdomain.ErrPathNotAccepted},
		{"dictionary", tmp, settingsdomain.ErrPathNotAFile},
		{"dictionary", filepath.Join(tmp, "absent.txt"), settingsdomain.ErrPathNotFound},
		{"dictionary", 3.0, settingsdomain.ErrPathNotFound},
		{"model", "anything", nil},
	} {
		err := host.Management.Settings.CheckPluginSetting("md.numen.sample", tc.key, tc.value)
		if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
			t.Errorf("%s = %v: err = %v, want %v", tc.key, tc.value, err, tc.want)
		}
	}
}
