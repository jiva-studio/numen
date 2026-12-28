package container_test

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
)

// A file without a size uses the desktop's scale; unsetting GDK_DPI_SCALE keeps
// the tests independent of the session environment.
func TestMain(m *testing.M) {
	if err := os.Unsetenv("GDK_DPI_SCALE"); err != nil {
		log.Fatal(err)
	}
	os.Exit(indexfile.RunTests(m))
}

func openSettingsAt(path string) (settings.File, error) {
	return container.NewTestInstallation(container.Config{
		Paths: container.Paths{SettingsPath: path},
	}, nil).Settings()
}

// An unconfigured installation writes out its active settings, so a setting the
// user can turn off is visible in the file.
func TestAnUntouchedInstallationWritesTheNamingDown(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "numen.json")
	if _, err := openSettingsAt(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"syncTitleAndFilename": true`) {
		t.Errorf("the naming is not in the file it wrote:\n%s", raw)
	}
}
