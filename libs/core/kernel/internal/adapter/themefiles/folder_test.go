package themefiles_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	themedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/themefiles"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/watchhub"
)

// Each read of the user's themes opens the folder again: a folder removed since is made again, and the
// themes written into it are read.
func TestFolderOpensTheFolderAtEachRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "numen", "themes")
	folder := themefiles.NewFolder(func() (themefiles.Files, error) { return themefiles.OpenAt(dir, watchhub.NewHub()) }, func(err error) { t.Error(err) })

	if got := folder.ListOwnThemes(); len(got) != 0 {
		t.Fatalf("themes of a new folder = %v", getTitles(got))
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if got := folder.ListOwnThemes(); len(got) != 0 {
		t.Fatalf("themes of a removed folder = %v", getTitles(got))
	}
	if err := os.WriteFile(filepath.Join(dir, "Dusk.css"), []byte(":root { --bg: #111; }"), 0o644); err != nil {
		t.Fatalf("the removed folder was not made again: %v", err)
	}
	if got := getTitles(folder.ListOwnThemes()); !slices.Equal(got, []string{"Dusk"}) {
		t.Errorf("themes = %v, want [Dusk]", got)
	}
}

// A folder that cannot be made is reported at each read of the user's themes, and the presets are read
// without opening it.
func TestFolderReportsAFolderItCannotMakeAtEachRead(t *testing.T) {
	cannot := errors.New("permission denied")
	var reported []error
	folder := themefiles.NewFolder(func() (themefiles.Files, error) { return themefiles.Files{}, cannot }, func(err error) { reported = append(reported, err) })

	presets := folder.ListPresets()
	folder.ListOwnThemes()
	_, err := folder.ReadOwnTheme("Dusk")

	if len(presets) == 0 || len(reported) != 2 || !errors.Is(err, themedomain.ErrNoFolder) {
		t.Errorf("presets = %d, reported = %v, read error = %v", len(presets), reported, err)
	}
}
