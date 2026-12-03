package listtags_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tags"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/listtags"
)

type notes struct {
	tags map[string][]string
	err  error
}

func (n notes) GetMap(context.Context, domain.VaultID) (map[string][]string, error) {
	return n.tags, n.err
}

type recents struct {
	tags []string
	err  error
}

func (r recents) ListRecent(context.Context, domain.VaultID) ([]string, error) { return r.tags, r.err }

func TestTheListCountsTheTagsOfTheNotes(t *testing.T) {
	u := listtags.New(notes{tags: map[string][]string{
		"a.md": {"Port", "Sea"}, "b.md": {"Port"},
	}}, recents{})

	got, err := u.Execute(t.Context(), "v")
	if err != nil {
		t.Fatal(err)
	}

	want := []tags.Count{{Tag: "Port", Count: 2}, {Tag: "Sea", Count: 1}}
	if !slices.Equal(got.Tags, want) {
		t.Errorf("tags = %v, want %v", got.Tags, want)
	}
	if got.Recent == nil || len(got.Recent) != 0 {
		t.Errorf("recent = %#v, want an empty list", got.Recent)
	}
}

func TestARecentTagNoNoteHasIsLeftOutAndTheOthersAreSpelledAsTheNotesSpellThem(t *testing.T) {
	u := listtags.New(
		notes{tags: map[string][]string{"a.md": {"Port"}}},
		recents{tags: []string{"gone", "port"}})

	got, err := u.Execute(t.Context(), "v")
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(got.Recent, []string{"Port"}) {
		t.Errorf("recent = %v, want [Port]", got.Recent)
	}
}

func TestAFailureToReadTheTagsOrTheRecentTagsFailsTheList(t *testing.T) {
	broken := errors.New("broken")
	for name, u := range map[string]*listtags.UseCase{
		"tags":   listtags.New(notes{err: broken}, recents{}),
		"recent": listtags.New(notes{}, recents{err: broken}),
	} {
		if _, err := u.Execute(t.Context(), "v"); !errors.Is(err, broken) {
			t.Errorf("%s: error = %v, want %v", name, err, broken)
		}
	}
}
