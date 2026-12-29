package container

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textstore"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestOpeningAVaultKeepsTheTextsOfFilesItDoesNotMeet(t *testing.T) {
	t.Parallel()
	cfg := NewTestInstallation(Config{Paths: Paths{IndexPath: indexfile.GetPath(t)}}, nil)
	wiring := cfg.buildVaultWiring()
	db, err := vaultwiring.OpenIndex(wiring, t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	v := vaulttest.NewVault(t, map[string]string{"Links/Talk.md": "# Talk on heat\n", "Links/Lecture.md": "# Lecture on heat\n"})
	texts := textstore.NewStores(db.DB, v)
	versions := textversiontest.NewVersionsOfAnyPlugin(texts.Versions, texts.Files, texts.Readers, texts.Clock)
	talk := versions.PutText(t, v, "Links/Talk.md", "md.example.importer", "talk", "Warm air rises.")
	lecture := versions.PutText(t, v, "Links/Lecture.md", "md.example.importer", "lecture", "Heat flows downhill.")
	if err := os.Remove(filepath.Join(v.Path, "Links", "Talk.md")); err != nil {
		t.Fatal(err)
	}

	open := vaultwiring.CreateVaultOpener(wiring, db).Begin(t.Context(), v, nil, func(err error) { t.Errorf("the opening reported %v", err) })
	if _, err := open.Read(t.Context(), nil); err != nil {
		t.Fatal(err)
	}

	files := texts.ListFiles(t)
	for _, one := range []domain.TextVersion{talk, lecture} {
		if !slices.Contains(files, one.File) {
			t.Errorf("the text of %s is gone", one.Path)
		}
	}
}

// A save writes the note to a hidden copy beside it and renames the copy over the note; a crash in
// between leaves the copy, and the next opening of the vault removes it.
func TestOpeningAVaultRemovesTheCopyACrashedSaveLeft(t *testing.T) {
	t.Parallel()
	cfg := NewTestInstallation(Config{Paths: Paths{IndexPath: indexfile.GetPath(t)}}, nil)
	wiring := cfg.buildVaultWiring()
	db, err := vaultwiring.OpenIndex(wiring, t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	v := vaulttest.NewVault(t, map[string]string{
		"Rivers.md":                  "# Rivers\n",
		"Deltas/.Nile.md.2718281828": "# Nile\n\nHalf of a sa",
		"Deltas/.Nile.md.draft":      "# Nile, a hidden draft\n",
	})

	open := vaultwiring.CreateVaultOpener(wiring, db).Begin(t.Context(), v, nil, func(err error) { t.Errorf("the opening reported %v", err) })
	if _, err := open.Read(t.Context(), nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(v.Path, "Deltas", ".Nile.md.2718281828")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the copy a crashed save left is still in the vault (%v)", err)
	}
	if _, err := os.Stat(filepath.Join(v.Path, "Deltas", ".Nile.md.draft")); err != nil {
		t.Errorf("a hidden file that is no copy of a save was removed: %v", err)
	}
}
