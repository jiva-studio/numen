package manifestjson_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

func TestABrokenLocaleFileDoesNotHideTheOtherPlugins(t *testing.T) {
	for name, content := range map[string]string{
		"not JSON":            "{not json",
		"a value of no text":  `{"beds.title": 1}`,
		"a list":              "[]",
		"a text not in UTF-8": "{\"beds.title\": \"\xff\"}",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeSamplePlugin(t, dir)
			broken := filepath.Join(dir, "broken")
			if err := os.MkdirAll(filepath.Join(broken, "locales"), 0o755); err != nil {
				t.Fatal(err)
			}
			manifest := `{"id": "org.example.broken", "name": "Broken Plugin", "version": "1.0.0",
				"targets": ["desktop.notes"], "backend": {"entrypoint": "bin/broken"}}`
			if err := os.WriteFile(filepath.Join(broken, "manifest.json"), []byte(manifest), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(broken, "locales", "ru.json"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}

			found, problems := manifestjson.Discover([]string{dir})

			if len(found) != 1 || found[0].Manifest.ID != "org.example.sample" {
				t.Errorf("found = %v, want the plugin without the broken file", found)
			}
			if len(problems) != 1 || problems[0].Dir != broken || !strings.Contains(problems[0].Err.Error(), "locales/ru.json") {
				t.Errorf("problems = %v, want the locale file of the broken plugin", problems)
			}
		})
	}
}
