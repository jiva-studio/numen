package container

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textstore"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const entropyTalk = "Talks/Entropy.md"

// movedVersionsScene is a vault with one note whose transcript is recorded, and a search for lost
// texts that runs while the app moves the note, after the file moved and before its text versions did.
type movedVersionsScene struct {
	wiring  vaultwiring.Parts
	db      *vaultwiring.Index
	v       domain.Vault
	texts   *textstore.Stores
	version domain.TextVersion
	refresh indexing.Refresh
	lost    textversion.LostTextDeps
	done    chan struct{}
	held    chan struct{}
}

func newMovedVersionsScene(t *testing.T) *movedVersionsScene {
	t.Helper()
	cfg := NewTestInstallation(Config{Paths: Paths{IndexPath: indexfile.GetPath(t)}}, nil)
	wiring := cfg.buildVaultWiring()
	db, err := vaultwiring.OpenIndex(wiring, t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	v := vaulttest.NewVault(t, map[string]string{entropyTalk: "---\nurl: https://example.org/talks/entropy\n---\n\n# Talk on entropy\n"})
	s := &movedVersionsScene{wiring: wiring, db: db, v: v, texts: textstore.NewStores(db.DB, v), done: make(chan struct{}), held: make(chan struct{})}
	s.refresh = indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: wiring.Readers, Vaults: db.Vaults().Repository(), Notes: db.Notes().Repository(), Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: wiring.Clock,
		Ledger: db.Ledger,
	})
	texts := textversiontest.NewVersionsOfAnyPlugin(s.texts.Versions, s.texts.Files, s.texts.Readers, s.texts.Clock)
	s.lost = textversion.LostTextDeps{
		Texts: texts.Texts, Moves: heldMoves{VaultWriters: wiring.Writers, held: s.held},
		Files: textversion.NewFileLists(textversiontest.InstalledPlugins{}, db.Vaults().AbsentFiles()), Clock: wiring.Clock, Report: func(domain.VaultID) {},
	}
	if _, err := s.refresh.Execute(t.Context(), v, []string{entropyTalk}); err != nil {
		t.Fatal(err)
	}
	link := domain.TextSourceProperty{Key: "url", Value: "https://example.org/talks/entropy"}
	s.version = texts.PutPropertyText(
		t, v, entropyTalk, link, "md.example.transcriber", "Heat flows downhill.",
	)
	return s
}

func (s *movedVersionsScene) searchDuringMove(ctx context.Context, t *testing.T, from string) {
	t.Helper()
	go func() {
		defer close(s.done)
		if _, err := s.refresh.Execute(context.WithoutCancel(ctx), s.v, []string{from}); err != nil {
			t.Errorf("the refresh of %s failed: %v", from, err)
		}
		if err := textversion.NewDeleteLostTexts(s.lost).Execute(context.WithoutCancel(ctx), s.v); err != nil {
			t.Errorf("the search for lost texts failed: %v", err)
		}
	}()
	select {
	case <-s.done:
	case <-s.held:
	}
}

// indexAt reads the note at the path the move gave it, and searches for lost texts again.
func (s *movedVersionsScene) indexAt(t *testing.T, path string) {
	t.Helper()
	<-s.done
	if _, err := s.refresh.Execute(t.Context(), s.v, []string{path}); err != nil {
		t.Fatal(err)
	}
	s.lost.Moves = s.wiring.Writers
	if err := textversion.NewDeleteLostTexts(s.lost).Execute(t.Context(), s.v); err != nil {
		t.Fatal(err)
	}
}

func (s *movedVersionsScene) requireVersionAt(t *testing.T, path string) {
	t.Helper()
	<-s.done
	found := s.texts.ListRecords(t, path)
	if len(found) != 1 || found[0].Version.GetID() != s.version.GetID() {
		t.Errorf("%s has the text versions %+v, want the transcript of %s", path, found, entropyTalk)
	}
	if files := s.texts.ListFiles(t); len(files) != 1 {
		t.Errorf("the files of the texts are %v, want the transcript of %s", files, entropyTalk)
	}
}

// heldMoves tells when the search for lost texts starts waiting for the moves in progress.
type heldMoves struct {
	vaultwriter.VaultWriters
	held chan struct{}
}

func (m heldMoves) ExcludeMoves(ctx context.Context, v domain.Vault) (func(), error) {
	close(m.held)
	return m.VaultWriters.ExcludeMoves(ctx, v)
}

// versionsMovedDuringSearch files the text versions of a moved path once the search for lost texts waits.
type versionsMovedDuringSearch struct {
	note.VersionMover
	scene *movedVersionsScene
	t     *testing.T
}

func (m versionsMovedDuringSearch) MoveVersions(ctx context.Context, vaultID domain.VaultID, from, to string) error {
	m.scene.searchDuringMove(ctx, m.t, from)
	return m.VersionMover.MoveVersions(ctx, vaultID, from, to)
}

// sourcesMovedDuringSearch files the sources and the text versions of a moved path once the search for lost
// texts waits.
type sourcesMovedDuringSearch struct {
	sourceport.SourceRepository
	scene *movedVersionsScene
	t     *testing.T
}

func (m sourcesMovedDuringSearch) MoveSources(ctx context.Context, vaultID domain.VaultID, from, to string) error {
	m.scene.searchDuringMove(ctx, m.t, from)
	return m.SourceRepository.MoveSources(ctx, vaultID, from, to)
}

// A note put in the trash keeps its transcript in the trash when the search for lost texts
// runs between the move of the file and the move of its text versions.
func TestTrashingANoteDuringASearchForLostTextsKeepsItsTextVersions(t *testing.T) {
	t.Parallel()
	s := newMovedVersionsScene(t)
	filer := versionsMovedDuringSearch{VersionMover: s.db.Chunks().Sources(), scene: s, t: t}
	remove := note.NewRemove(s.wiring.Writers, s.db.Notes().Queries(), s.db.Chunks().Sources(), filer, nil, nil)

	res, err := remove.Execute(t.Context(), s.v, entropyTalk)
	if err != nil {
		t.Fatal(err)
	}

	s.requireVersionAt(t, res.Trashed)
}

// A note moved to another folder under another name keeps its transcript when the search for lost
// texts runs between the move of the file and the move of its text versions.
func TestMovingANoteDuringASearchForLostTextsKeepsItsTextVersions(t *testing.T) {
	t.Parallel()
	s := newMovedVersionsScene(t)
	const to = "Lectures/Heat.md"
	move := note.NewMove(note.MoveDeps{
		Readers: s.wiring.Readers, Writers: s.wiring.Writers, Links: s.db.Notes().Queries(), Names: s.db.Notes().Queries(),
		Sources: sourcesMovedDuringSearch{SourceRepository: s.db.Chunks().Sources(), scene: s, t: t}, Now: s.wiring.Clock, Entropy: testsupport.NewEntropy(),
	})

	if _, _, err := note.NewMoveFile(move, s.db.Chunks().Sources(), nil).Execute(t.Context(), s.v, entropyTalk, to); err != nil {
		t.Fatal(err)
	}
	s.indexAt(t, to)

	s.requireVersionAt(t, to)
}

// A note renamed in its folder keeps its transcript when the search for lost texts runs
// between the move of the file and the move of its text versions.
func TestRenamingANoteDuringASearchForLostTextsKeepsItsTextVersions(t *testing.T) {
	t.Parallel()
	s := newMovedVersionsScene(t)
	const to = "Talks/Heat.md"
	move := note.NewMove(note.MoveDeps{
		Readers: s.wiring.Readers, Writers: s.wiring.Writers, Links: s.db.Notes().Queries(), Names: s.db.Notes().Queries(),
		Sources: sourcesMovedDuringSearch{SourceRepository: s.db.Chunks().Sources(), scene: s, t: t}, Now: s.wiring.Clock, Entropy: testsupport.NewEntropy(),
	})

	if _, err := move.Execute(t.Context(), s.v, entropyTalk, to); err != nil {
		t.Fatal(err)
	}
	s.indexAt(t, to)

	s.requireVersionAt(t, to)
}
