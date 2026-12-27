package container

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// The text versions recorded for a path the index and the vault no longer hold are removed when the
// vault opens, with the file the plugin that textVersion each one keeps for it.
func TestOpeningAVaultRemovesTheTextVersionsOfMissingPaths(t *testing.T) {
	t.Parallel()
	cfg := NewTestInstallation(Config{Paths: Paths{IndexPath: indexfile.GetPath(t)}}, nil)
	wiring := cfg.buildVaultWiring()
	db, err := vaultwiring.OpenIndex(wiring, t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	v := vaulttest.NewVault(t, map[string]string{"Links/Lecture.md": "---\ntitle: Lecture\n---\n\n# Lecture on heat\n"})
	files, err := derivedfile.TextStores{Options: wiring.Options}.Open(v)
	if err != nil {
		t.Fatal(err)
	}
	put := func(path, key string) domain.TextVersion {
		textVersion := domain.TextVersion{
			Path: path, PluginID: "md.example.importer", Key: key, Kind: "transcript", File: key + ".jsonl",
			InputHash: "input", TextHash: "text", CreateTime: time.Date(2026, 4, 2, 10, 0, 0, 0, time.UTC),
		}
		if _, err := files.WriteTextFile(t.Context(), textVersion.PluginID, textVersion.File, []domain.TextSegment{{Text: "Warm air rises."}}); err != nil {
			t.Fatal(err)
		}
		if err := db.Vaults().TextVersions().SaveVersion(t.Context(), v.ID, textVersion); err != nil {
			t.Fatal(err)
		}
		return textVersion
	}
	orphan := put("Links/Talk.md", "talk")
	lecture := put("Links/Lecture.md", "lecture")

	open := vaultwiring.CreateVaultOpener(wiring, db).Begin(t.Context(), v, nil, func(err error) { t.Errorf("the opening reported %v", err) })
	if _, err := open.Read(t.Context(), nil); err != nil {
		t.Fatal(err)
	}

	for _, one := range []struct {
		textVersion domain.TextVersion
		isPresent   bool
	}{{orphan, false}, {lecture, true}} {
		found, err := db.Vaults().TextVersions().GetVersions(t.Context(), v.ID, one.textVersion.Path)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(found) == 1; got != one.isPresent {
			t.Errorf("%s has the text versions %+v, present %v", one.textVersion.Path, found, one.isPresent)
		}
		_, err = files.ReadTextFile(t.Context(), one.textVersion.PluginID, one.textVersion.File)
		if hasFile := !errors.Is(err, textdomain.ErrNoText); hasFile != one.isPresent {
			t.Errorf("the file %s of %s is present %v, want %v (%v)", one.textVersion.File, one.textVersion.Path, hasFile, one.isPresent, err)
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
