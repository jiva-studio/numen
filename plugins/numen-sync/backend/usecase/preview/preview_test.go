package preview_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/preview"
)

const (
	source domain.VaultID = "Test"
	target domain.VaultID = "Copy"
)

type world struct {
	a, b   *synctest.Computer
	remote string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	a := synctest.NewFirstComputer(t, server, clock, string(source), words)
	a.Connect(t, source)
	b := synctest.NewSecondComputer(t, server, clock, string(target), words, a)
	return &world{a: a, b: b, remote: a.Link(t, source).RemoteVaultID}
}

func (w *world) syncedNote(t *testing.T, path, text string) {
	t.Helper()
	w.a.WriteNote(source, path, text)
	if err := w.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}
}

func (w *world) preview(t *testing.T) preview.Preview {
	t.Helper()
	got, err := preview.NewPreviewConnect(w.b.PreviewDeps()).Execute(t.Context(), preview.Input{VaultID: target, RemoteID: w.remote})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPreviewConnect_SortsEveryNoteOfBothSidesByHowTheyMeet(t *testing.T) {
	w := newWorld(t)
	w.syncedNote(t, "Shopping list.md", "milk")
	w.syncedNote(t, "Plan.md", "eggs")
	w.syncedNote(t, "Food/Soup.md", "leek")
	w.b.WriteNote(target, "Shopping list.md", "milk")
	w.b.WriteNote(target, "Plan.md", "tea")
	w.b.WriteNote(target, "Ideas.md", "walk")

	got := w.preview(t)

	want := preview.Preview{
		Same: []string{"Shopping list.md"}, LocalOnly: []string{"Ideas.md"}, RemoteOnly: []string{"Food/Soup.md"}, Differ: []string{"Plan.md"},
	}
	if !slices.Equal(got.Same, want.Same) || !slices.Equal(got.LocalOnly, want.LocalOnly) ||
		!slices.Equal(got.RemoteOnly, want.RemoteOnly) || !slices.Equal(got.Differ, want.Differ) {
		t.Errorf("preview = %+v, want %+v", got, want)
	}
}

func TestPreviewConnect_IgnoresANoteThatTheServerHasAsRemoved(t *testing.T) {
	w := newWorld(t)
	w.a.RotateVaultKeys(t)
	vault := w.a.GetVault(t, source)
	outcomes, err := commit.NewCommitRevisions(w.a.CommitDeps()).Execute(t.Context(), ports.CommitInput{
		Vault: vault, Files: []transfer.File{{Path: "Shopping list.md", Content: []byte("milk")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	w.a.CommitRemoval(t, vault, "Shopping list.md", outcomes[0])
	w.b.WriteNote(target, "Shopping list.md", "milk")

	got := w.preview(t)

	if len(got.RemoteOnly) != 0 || len(got.Differ) != 0 || len(got.Same) != 0 || !slices.Equal(got.LocalOnly, []string{"Shopping list.md"}) {
		t.Errorf("preview = %+v, want the note of the folder alone, as the removal is no head", got)
	}
}
