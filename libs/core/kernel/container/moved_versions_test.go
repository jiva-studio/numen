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

// movedVersionsScene is a vault with one note whose transcript is recorded, and a refresh of the
// note's path that runs while the app moves the note, after the file moved and before its text versions did.
type movedVersionsScene struct {
	wiring  vaultwiring.Parts
	db      *vaultwiring.Index
	v       domain.Vault
	texts   *textstore.Stores
	version domain.TextVersion
	refresh indexing.Refresh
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
		Ledger: db.Ledger, Versions: textversion.NewTrashVersions(
			textversiontest.NewVersionsOfAnyPlugin(s.texts.Versions, s.texts.Files, s.texts.Readers, s.texts.Clock).Texts, heldMoves{VaultWriters: wiring.Writers, held: s.held}, func(domain.VaultID) {},
		),
	})
	if _, err := s.refresh.Execute(t.Context(), v, []string{entropyTalk}); err != nil {
		t.Fatal(err)
	}
	link := domain.TextSourceProperty{Key: "url", Value: "https://example.org/talks/entropy"}
	s.version = textversiontest.NewVersionsOfAnyPlugin(s.texts.Versions, s.texts.Files, s.texts.Readers, s.texts.Clock).PutPropertyText(
		t, v, entropyTalk, link, "md.example.transcriber", "transcript", "Heat flows downhill.",
	)
	return s
}

func (s *movedVersionsScene) refreshDuringMove(ctx context.Context, t *testing.T, from string) {
	t.Helper()
	go func() {
		defer close(s.done)
		if _, err := s.refresh.Execute(context.WithoutCancel(ctx), s.v, []string{from}); err != nil {
			t.Errorf("the refresh of %s failed: %v", from, err)
		}
	}()
	select {
	case <-s.done:
	case <-s.held:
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

// heldMoves tells when a deletion of text versions starts waiting for the moves in progress.
type heldMoves struct {
	vaultwriter.VaultWriters
	held chan struct{}
}

func (m heldMoves) ExcludeMoves(ctx context.Context, v domain.Vault) (func(), error) {
	close(m.held)
	return m.VaultWriters.ExcludeMoves(ctx, v)
}

// versionsMovedDuringRefresh files the text versions of a moved path once the refresh of that path has run.
type versionsMovedDuringRefresh struct {
	note.VersionMover
	scene *movedVersionsScene
	t     *testing.T
}

func (m versionsMovedDuringRefresh) MoveVersions(ctx context.Context, vaultID domain.VaultID, from, to string) error {
	m.scene.refreshDuringMove(ctx, m.t, from)
	return m.VersionMover.MoveVersions(ctx, vaultID, from, to)
}

// sourcesMovedDuringRefresh files the sources and the text versions of a moved path once the refresh of
// that path has run.
type sourcesMovedDuringRefresh struct {
	sourceport.SourceRepository
	scene *movedVersionsScene
	t     *testing.T
}

func (m sourcesMovedDuringRefresh) MoveSources(ctx context.Context, vaultID domain.VaultID, from, to string) error {
	m.scene.refreshDuringMove(ctx, m.t, from)
	return m.SourceRepository.MoveSources(ctx, vaultID, from, to)
}

// A note put in the trash keeps its transcript in the trash when the watcher's refresh of its old path
// runs between the move of the file and the move of its text versions.
func TestTrashingANoteDuringARefreshKeepsItsTextVersions(t *testing.T) {
	t.Parallel()
	s := newMovedVersionsScene(t)
	filer := versionsMovedDuringRefresh{VersionMover: s.db.Chunks().Sources(), scene: s, t: t}
	remove := note.NewRemove(s.wiring.Writers, s.db.Notes().Queries(), s.db.Chunks().Sources(), filer, nil, nil)

	res, err := remove.Execute(t.Context(), s.v, entropyTalk)
	if err != nil {
		t.Fatal(err)
	}

	s.requireVersionAt(t, res.Trashed)
}

// A note moved to another folder under another name keeps its transcript when the watcher's refresh of
// its old path runs between the move of the file and the move of its text versions.
func TestMovingANoteDuringARefreshKeepsItsTextVersions(t *testing.T) {
	t.Parallel()
	s := newMovedVersionsScene(t)
	const to = "Lectures/Heat.md"
	move := note.NewMove(note.MoveDeps{
		Readers: s.wiring.Readers, Writers: s.wiring.Writers, Links: s.db.Notes().Queries(), Names: s.db.Notes().Queries(),
		Sources: sourcesMovedDuringRefresh{SourceRepository: s.db.Chunks().Sources(), scene: s, t: t}, Now: s.wiring.Clock, Entropy: testsupport.NewEntropy(),
	})

	if _, _, err := note.NewMoveFile(move, s.db.Chunks().Sources(), nil).Execute(t.Context(), s.v, entropyTalk, to); err != nil {
		t.Fatal(err)
	}

	s.requireVersionAt(t, to)
}

// A note renamed in its folder keeps its transcript when the watcher's refresh of its old path runs
// between the move of the file and the move of its text versions.
func TestRenamingANoteDuringARefreshKeepsItsTextVersions(t *testing.T) {
	t.Parallel()
	s := newMovedVersionsScene(t)
	const to = "Talks/Heat.md"
	move := note.NewMove(note.MoveDeps{
		Readers: s.wiring.Readers, Writers: s.wiring.Writers, Links: s.db.Notes().Queries(), Names: s.db.Notes().Queries(),
		Sources: sourcesMovedDuringRefresh{SourceRepository: s.db.Chunks().Sources(), scene: s, t: t}, Now: s.wiring.Clock, Entropy: testsupport.NewEntropy(),
	})

	if _, err := move.Execute(t.Context(), s.v, entropyTalk, to); err != nil {
		t.Fatal(err)
	}

	s.requireVersionAt(t, to)
}
