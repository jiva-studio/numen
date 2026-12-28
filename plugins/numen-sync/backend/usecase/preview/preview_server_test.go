package preview_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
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
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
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
