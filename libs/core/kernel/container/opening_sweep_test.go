package container

import (
	"errors"
	"testing"
	"time"

	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// The text versions recorded for a path the index and the vault no longer hold are removed when the
// vault opens, with the file the plugin that made each one keeps for it.
func TestOpeningAVaultRemovesTheTextVersionsOfPathsItNoLongerHolds(t *testing.T) {
	cfg := NewTestInstallation(Config{Paths: Paths{IndexPath: indexfile.GetPath(t)}}, nil)
	wiring := cfg.buildVaultWiring()
	db, err := openIndex(wiring, t.Context())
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
		made := domain.TextVersion{
			Path: path, PluginID: "md.example.importer", Key: key, Kind: "transcript", File: key + ".jsonl",
			InputHash: "input", TextHash: "text", CreateTime: time.Date(2026, 4, 2, 10, 0, 0, 0, time.UTC),
		}
		if _, err := files.WriteTextFile(t.Context(), made.PluginID, made.File, []domain.TextSegment{{Text: "Warm air rises."}}); err != nil {
			t.Fatal(err)
		}
		if err := db.TextVersions().SaveVersion(t.Context(), v.ID, made); err != nil {
			t.Fatal(err)
		}
		return made
	}
	orphan := put("Links/Talk.md", "talk")
	kept := put("Links/Lecture.md", "lecture")

	open := createVaultOpener(wiring, db).Begin(t.Context(), v, nil, func(err error) { t.Errorf("the opening reported %v", err) })
	if _, err := open.Read(t.Context(), nil); err != nil {
		t.Fatal(err)
	}

	for _, one := range []struct {
		made   domain.TextVersion
		isKept bool
	}{{orphan, false}, {kept, true}} {
		found, err := db.TextVersions().GetVersions(t.Context(), v.ID, one.made.Path)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(found) == 1; got != one.isKept {
			t.Errorf("%s has the text versions %+v, kept %v", one.made.Path, found, one.isKept)
		}
		_, err = files.ReadTextFile(t.Context(), one.made.PluginID, one.made.File)
		if hasFile := !errors.Is(err, textdomain.ErrNoText); hasFile != one.isKept {
			t.Errorf("the file %s of %s is kept %v, want %v (%v)", one.made.File, one.made.Path, hasFile, one.isKept, err)
		}
	}
}
