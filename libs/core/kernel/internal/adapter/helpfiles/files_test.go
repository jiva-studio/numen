package helpfiles_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/helpfiles"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/themefiles"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const tidesManifest = `{"id": "org.example.tides", "name": "Tides", "version": "1.0.0", "protocol": 1}`

func TestAPluginWithAFolderIsReadFromIt(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "help"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "help", "tides.md"), []byte("From the folder."), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := helpfiles.New(themefiles.NewLinkedFiles()).ReadHelpFile(manifest.DiscoveredPlugin{Dir: dir}, "help/tides.md")

	if err != nil || got != "From the folder." {
		t.Errorf("read %q and %v", got, err)
	}
}

func TestALinkedPluginIsReadFromItsFiles(t *testing.T) {
	linked := themefiles.NewLinkedFiles()
	registrar := themefiles.LinkedRegistrar[int]{
		Register: func([]byte, int, themefiles.PluginFiles) error { return nil },
		Files:    linked,
	}
	files := fstest.MapFS{"help/tides.md": {Data: []byte("From the binary.")}}
	if err := registrar.RegisterBuiltIn([]byte(tidesManifest), 0, files); err != nil {
		t.Fatal(err)
	}
	tides := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "org.example.tides"}}

	got, err := helpfiles.New(linked).ReadHelpFile(tides, "help/tides.md")

	if err != nil || got != "From the binary." {
		t.Errorf("read %q and %v", got, err)
	}
	other := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "org.example.birds"}}
	if _, err := helpfiles.New(linked).ReadHelpFile(other, "help/tides.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a plugin without files: %v", err)
	}
}
