package localchanges

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/missingfiles"
)

type findHost struct {
	scanFakeHost
	absent *detectFakeAbsent
}

func (h *findHost) GetAbsent(_ domain.VaultID) ports.Absent { return h.absent }

type findFixture struct {
	scan  *scanFixture
	state *detectFakeState
	uc    *FindMoves
}

func newFindFixture() *findFixture {
	sf, state := newScanFixture(), newDetectFakeState()
	vault := &findHost{scanFakeHost: scanFakeHost{files: sf.files, store: sf.store}, absent: &detectFakeAbsent{}}
	detect := NewDetectMoves(DetectDeps{Host: vault, State: state, Clock: sf.clock, Delay: func() time.Duration { return time.Minute }})
	scan := NewScanLocalChanges(Deps{Host: vault, State: sf.sightings, Missing: missingfiles.NewListMissingFiles(vault, nil), Clock: sf.clock})
	return &findFixture{scan: sf, state: state, uc: NewFindMoves(scan, detect)}
}

func (f *findFixture) add(filePath, content string, modifiedAt time.Time) {
	hash, size := note.Hash([]byte(content)), int64(len(content))
	f.scan.sightings.snapshots[filePath] = note.FileSnapshot{Hash: hash, Size: size, ModifiedAt: modifiedAt.UnixNano()}
	f.scan.files.stats[filePath] = domain.FileStat{Path: filePath, Hash: hash, Size: size, ModTime: modifiedAt}
}

func TestFindMoves_FindsARecentFileWithTheContentOfAMissingOne(t *testing.T) {
	for name, age := range map[string]time.Duration{"old": time.Hour, "just written": time.Second} {
		t.Run(name, func(t *testing.T) {
			f := newFindFixture()
			f.add("Groceries.md", "milk", f.scan.clock.now.Add(-age))

			moves, err := f.uc.Execute(t.Context(), "v1", []transfer.FileRecord{makeDetectRecord(1, "Shopping list.md", "milk")})

			if err != nil || len(moves) != 1 || moves[0].To != "Groceries.md" || moves[0].Record.Path != "Shopping list.md" {
				t.Errorf("Execute() = (%+v, %v), want Shopping list.md moved to Groceries.md", moves, err)
			}
		})
	}
}

func TestFindMovesFindsEachFileOfAMovedFolder(t *testing.T) {
	f := newFindFixture()
	written := f.scan.clock.now.Add(-time.Hour)
	f.add("Meals/Menu.md", "soup", written)
	f.add("Meals/Shopping list.md", "milk", written)

	moves, err := f.uc.Execute(t.Context(), "v1", []transfer.FileRecord{
		makeDetectRecord(1, "Food/Menu.md", "soup"), makeDetectRecord(2, "Food/Shopping list.md", "milk"),
	})

	if err != nil || len(moves) != 2 || moves[0].To != "Meals/Menu.md" || moves[1].To != "Meals/Shopping list.md" {
		t.Errorf("Execute() = (%+v, %v), want both files moved to Meals", moves, err)
	}
}

func TestFindMovesFindsARenameOfTheLetterCaseWhereBothSpellingsOpenTheFile(t *testing.T) {
	f := newFindFixture()
	f.add("shopping list.md", "milk", f.scan.clock.now.Add(-time.Hour))
	f.scan.files.stats["Shopping list.md"] = f.scan.files.stats["shopping list.md"]

	moves, err := f.uc.Execute(t.Context(), "v1", []transfer.FileRecord{makeDetectRecord(1, "Shopping list.md", "milk")})

	if err != nil || len(moves) != 1 || moves[0].To != "shopping list.md" {
		t.Errorf("Execute() = (%+v, %v), want the new letter case", moves, err)
	}
}

func TestFindMoves_DoesNotChangeTheAbsencesOfTheVault(t *testing.T) {
	f := newFindFixture()

	moves, err := f.uc.Execute(t.Context(), "v1", []transfer.FileRecord{makeDetectRecord(1, "Shopping list.md", "milk")})

	if err != nil || len(moves) != 0 || f.state.writeAbsencesHits != 0 {
		t.Errorf("Execute() = (%+v, %v) with %d writes, want no move and no write", moves, err, f.state.writeAbsencesHits)
	}
}

func TestFindMovesReturnsTheErrorOfTheScan(t *testing.T) {
	f := newFindFixture()
	f.scan.sightings.readErr = errors.New("read the sightings")

	if _, err := f.uc.Execute(t.Context(), "v1", nil); !errors.Is(err, f.scan.sightings.readErr) {
		t.Errorf("Execute() err = %v, want %v", err, f.scan.sightings.readErr)
	}
}

func TestFindMoves_WithARecordOfTheServiceFolder(t *testing.T) {
	f := newFindFixture()
	f.add("Groceries.md", "milk", f.scan.clock.now.Add(-time.Hour))

	moves, err := f.uc.Execute(t.Context(), "v1", []transfer.FileRecord{makeDetectRecord(1, ".numen/demo/atlas.db", "milk")})

	if err != nil || len(moves) != 0 {
		t.Errorf("Execute() = (%+v, %v), want no move", moves, err)
	}
}
