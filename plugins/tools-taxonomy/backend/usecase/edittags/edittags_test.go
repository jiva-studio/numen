package edittags_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tags"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/edittags"
)

// garden is a vault whose files have content and whose index has indexed. A write is recorded and changes no file;
// refused is the error of the write of a note.
type garden struct {
	content  map[string]string
	indexed  map[string][]string
	indexErr error
	readErr  error
	refused  map[string]error
	writes   []host.FrontmatterWrite
	answer   func(call int, results []host.FrontmatterResult) ([]host.FrontmatterResult, error)
	calls    int
}

func newGarden(content map[string]string) *garden {
	g := &garden{content: content, indexed: map[string][]string{}, refused: map[string]error{}}
	for path, text := range content {
		if list := tags.Parse(markdown.Parse(domain.FileStat{}, []byte(text)).Frontmatter[tags.FrontmatterKey]); len(list) > 0 {
			g.indexed[path] = list
		}
	}
	return g
}

func (g *garden) GetMap(context.Context, domain.VaultID) (map[string][]string, error) {
	return g.indexed, g.indexErr
}

func (g *garden) Read(_ context.Context, path string) ([]byte, domain.FileStat, error) {
	content, isThere := g.content[path]
	if !isThere {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return []byte(content), getStat(path), g.readErr
}

func (g *garden) WriteFrontmatter(_ context.Context, writes []host.FrontmatterWrite) ([]host.FrontmatterResult, error) {
	if len(writes) > 1000 {
		return nil, fmt.Errorf("too many notes: %d", len(writes))
	}
	g.calls++
	g.writes = append(g.writes, writes...)
	results := make([]host.FrontmatterResult, len(writes))
	for i, one := range writes {
		results[i].Err = g.refused[one.Path]
		if results[i].Err == nil {
			results[i].Stat.Hash = "written " + one.Path
		}
	}
	if g.answer != nil {
		return g.answer(g.calls, results)
	}
	return results, nil
}

func (g *garden) newUseCase() *edittags.UseCase {
	return edittags.New(g, func(domain.VaultID) edittags.Vault { return edittags.Vault{Files: g, Properties: g} })
}

func getStat(path string) domain.FileStat { return domain.FileStat{Path: path, Hash: "read " + path} }

func newWrite(path string, list ...string) host.FrontmatterWrite {
	var value any
	if len(list) > 0 {
		value = list
	}
	return host.FrontmatterWrite{Path: path, Values: map[string]any{tags.FrontmatterKey: value}, Baseline: getStat(path)}
}

func (g *garden) requireWrites(t *testing.T, want ...host.FrontmatterWrite) {
	t.Helper()
	if !reflect.DeepEqual(g.writes, want) {
		t.Errorf("the host got %+v, want %+v", g.writes, want)
	}
}

func hasError(err error, want string) bool {
	return err != nil && strings.Contains(err.Error(), want)
}

func TestAddAppendsTheTagsTheNoteDoesNotHave(t *testing.T) {
	g := newGarden(map[string]string{
		"Quay.md": "---\ntags: [Harbor]\n---\nThe quay.\n", "Dock.md": "# Dock\n", "Weir.md": "---\ntags: [Harbor, Ships]\n---\n",
	})

	results, err := g.newUseCase().Add(t.Context(), "garden", []edittags.Change{
		{Path: "Quay.md", Tags: []string{"Harbor", "Projects/Web"}},
		{Path: "Dock.md", Tags: []string{"#Ships"}},
		{Path: "Weir.md", Tags: []string{"#Ships", "Harbor"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	g.requireWrites(t, newWrite("Quay.md", "Harbor", "Projects/Web"), newWrite("Dock.md", "Ships"))
	want := []edittags.Result{
		{Path: "Quay.md", Tags: []string{"Harbor", "Projects/Web"}, Fingerprint: "written Quay.md"},
		{Path: "Dock.md", Tags: []string{"Ships"}, Fingerprint: "written Dock.md"},
		{Path: "Weir.md", Tags: []string{"Harbor", "Ships"}, Fingerprint: "read Weir.md"},
	}
	if !reflect.DeepEqual(results, want) {
		t.Errorf("Add gave %+v, want %+v", results, want)
	}
}

func TestAddReportsEachNoteItCannotChangeAndWritesTheOthers(t *testing.T) {
	g := newGarden(map[string]string{
		"Quay.md": "---\ntags: [Harbor]\n---\n", "Ford.md": "---\ntags: [river]\n---\n", "Map.png": "png",
		"Weir.md": "---\ntags: [Harbor\n---\n", "Dock.md": "# Dock\n",
	})
	g.refused["Quay.md"] = host.ErrStale
	changes := []edittags.Change{
		{Path: "Quay.md", Tags: []string{"Ships"}},
		{Path: "Ford.md", Tags: []string{"Harbor", "River"}},
		{Path: "Map.png", Tags: []string{"Ships"}},
		{Path: "Weir.md", Tags: []string{"Ships"}},
		{Path: "Missing.md", Tags: []string{"Ships"}},
		{Path: " ", Tags: []string{"Ships"}},
		{Path: "Dock.md", Tags: []string{"#", " "}},
		{Path: "Dock.md", Tags: []string{"Ships"}},
	}

	results, err := g.newUseCase().Add(t.Context(), "garden", changes)
	if err != nil {
		t.Fatal(err)
	}

	g.requireWrites(t, newWrite("Quay.md", "Harbor", "Ships"), newWrite("Dock.md", "Ships"))
	for i, want := range []string{
		"Quay.md changed while its tags were written; it is unchanged, call again",
		"the note has river in another spelling; tag_rename",
		"Map.png is not a note",
		"Weir.md has a frontmatter that cannot be read",
		"Missing.md does not exist",
		"path is required",
		"Dock.md: tags is required",
	} {
		if got := results[i]; got.Path != changes[i].Path || !hasError(got.Err, want) || got.Tags != nil || got.Fingerprint != "" {
			t.Errorf("result %d is %+v, want %s without tags and the error %q", i, got, changes[i].Path, want)
		}
	}
	if last := results[7]; last.Err != nil || !slices.Equal(last.Tags, []string{"Ships"}) {
		t.Errorf("the result of Dock.md is %+v, want the tag Ships", last)
	}
}

func TestAddAcceptsOneToFiftyNotes(t *testing.T) {
	changes := slices.Repeat([]edittags.Change{{Path: "Dock.md", Tags: []string{"Ships"}}}, 51)
	for count, want := range map[int]string{0: "notes is required", 50: "", 51: "51 notes is more than 50"} {
		g := newGarden(map[string]string{"Dock.md": "# Dock\n"})
		results, err := g.newUseCase().Add(t.Context(), "garden", changes[:count])
		if want == "" && (err != nil || len(results) != count) || want != "" && (!hasError(err, want) || len(g.writes) != 0) {
			t.Errorf("Add of %d notes gave %d results, %d writes and the error %v, want %q", count, len(results), len(g.writes), err, want)
		}
	}
}

func TestAChangeReturnsTheErrorOfTheHost(t *testing.T) {
	errHost := errors.New("the host stopped")
	change := edittags.Change{Path: "Quay.md", Tags: []string{"Ships"}}
	for name, answer := range map[string]func(int, []host.FrontmatterResult) ([]host.FrontmatterResult, error){
		"write the tags of 1 notes: the host stopped":        func(int, []host.FrontmatterResult) ([]host.FrontmatterResult, error) { return nil, errHost },
		"write the tags of 1 notes: the host answered for 0": func(int, []host.FrontmatterResult) ([]host.FrontmatterResult, error) { return nil, nil },
	} {
		g := newGarden(map[string]string{"Quay.md": "# Quay\n"})
		g.answer = answer
		if _, err := g.newUseCase().Add(t.Context(), "garden", []edittags.Change{change}); !hasError(err, name) {
			t.Errorf("Add gave the error %v, want %q", err, name)
		}
		g = newGarden(map[string]string{"Quay.md": "---\ntags: [Ships]\n---\n"})
		g.answer = answer
		if _, err := g.newUseCase().Remove(t.Context(), "garden", change); !hasError(err, name) {
			t.Errorf("Remove gave the error %v, want %q", err, name)
		}
	}

	g := newGarden(map[string]string{"Quay.md": "# Quay\n"})
	g.readErr = errHost
	if _, err := g.newUseCase().Remove(t.Context(), "garden", change); !errors.Is(err, errHost) || !hasError(err, "Quay.md cannot be read") {
		t.Errorf("Remove gave the error %v, want Quay.md named and the error of the host", err)
	}
}

func TestRemoveRemovesTheTagsAndKeepsTheNestedOnes(t *testing.T) {
	for name, c := range map[string]struct {
		has, removed, left []string
	}{
		"a nested tag stays":                   {[]string{"Projects", "Projects/Web", "Harbor"}, []string{"projects", "#Harbor"}, []string{"Projects/Web"}},
		"the key is removed with the last tag": {[]string{"Harbor"}, []string{"Harbor"}, nil},
	} {
		g := newGarden(map[string]string{"Quay.md": "---\ntags: [" + strings.Join(c.has, ", ") + "]\n---\n"})

		result, err := g.newUseCase().Remove(t.Context(), "garden", edittags.Change{Path: "Quay.md", Tags: c.removed})
		if err != nil {
			t.Fatal(err)
		}

		if !slices.Equal(result.Tags, c.left) || result.Fingerprint != "written Quay.md" {
			t.Errorf("%s: Remove gave %+v, want %q left", name, result, c.left)
		}
		g.requireWrites(t, newWrite("Quay.md", c.left...))
	}
}

func TestRemoveOfATagTheNoteDoesNotHaveWritesNothing(t *testing.T) {
	g := newGarden(map[string]string{"Quay.md": "---\ntags: [Harbor, Ships]\n---\n"})

	_, err := g.newUseCase().Remove(t.Context(), "garden", edittags.Change{Path: "Quay.md", Tags: []string{"Ships", "Wharf"}})

	if !hasError(err, "Quay.md has no tag Wharf") {
		t.Errorf("Remove gave the error %v, want Wharf named", err)
	}
	g.requireWrites(t)
}

func TestRenameWritesTheNotesWithTheTagOrANestedOne(t *testing.T) {
	for name, c := range map[string]struct {
		notes    map[string]string
		from, to string
		writes   []host.FrontmatterWrite
		isMerged bool
	}{
		"every spelling becomes the new one": {
			map[string]string{"Delta.md": "Port, river", "Dock.md": "Riverside", "Ford.md": "RIVER", "Quay.md": "River, Port"}, "river", "River",
			[]host.FrontmatterWrite{newWrite("Delta.md", "Port", "River"), newWrite("Ford.md", "River")}, false,
		},
		"the spelling every note has": {map[string]string{"Quay.md": "River, Port"}, "River", "River", nil, false},
		"the nested tags of a tag no note has itself": {
			map[string]string{"Site.md": "Projects/Web, ProjectsOld"}, "Projects", "Work", []host.FrontmatterWrite{newWrite("Site.md", "Work/Web", "ProjectsOld")}, false,
		},
		"a name nested under the old one": {
			map[string]string{"Site.md": "Projects, Projects/Web"}, "Projects", "Projects/Old",
			[]host.FrontmatterWrite{newWrite("Site.md", "Projects/Old", "Projects/Old/Web")}, false,
		},
		"a note with both tags keeps one": {
			map[string]string{"Site.md": "Work, Port, Projects", "Plan.md": "Work"}, "#Projects", "Work",
			[]host.FrontmatterWrite{newWrite("Site.md", "Work", "Port")}, true,
		},
		"another note has the new name in another case": {
			map[string]string{"Site.md": "Projects", "Plan.md": "work"}, "Projects", "Work", []host.FrontmatterWrite{newWrite("Site.md", "Work")}, true,
		},
		"another note has a tag nested under the new name": {
			map[string]string{"Site.md": "Projects", "Plan.md": "Work/Api"}, "Projects", "Work", []host.FrontmatterWrite{newWrite("Site.md", "Work")}, true,
		},
		"another note has a tag that begins the same": {
			map[string]string{"Site.md": "Projects", "Plan.md": "Workshop"}, "Projects", "Work", []host.FrontmatterWrite{newWrite("Site.md", "Work")}, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			content := map[string]string{"Empty.md": "# no tags\n"}
			for path, list := range c.notes {
				content[path] = "---\ntags: [" + list + "]\n---\n"
			}
			g := newGarden(content)

			got, err := g.newUseCase().Rename(t.Context(), "garden", c.from, c.to)

			if err != nil || got.ChangedCount != len(c.writes) || got.IsMerged != c.isMerged || len(got.Failures) != 0 {
				t.Errorf("Rename gave %+v, %v, want %d notes changed and isMerged %t", got, err, len(c.writes), c.isMerged)
			}
			g.requireWrites(t, c.writes...)
		})
	}
}

func TestRenameRejectsAnUnknownTagAndAnEmptyName(t *testing.T) {
	g := newGarden(map[string]string{"Quay.md": "---\ntags: [River]\n---\n"})
	for _, c := range []struct{ from, to, want string }{
		{from: "Riv", to: "Lake", want: "no note has the tag Riv"},
		{from: " # / ", to: "Lake", want: "from is required"},
		{from: "River", to: "#", want: "to is required"},
	} {
		if _, err := g.newUseCase().Rename(t.Context(), "garden", c.from, c.to); !hasError(err, c.want) {
			t.Errorf("Rename of %q to %q gave the error %v, want %q", c.from, c.to, err, c.want)
		}
	}
	g.requireWrites(t)

	g.indexErr = errors.New("the index is busy")
	if _, err := g.newUseCase().Rename(t.Context(), "garden", "River", "Lake"); !errors.Is(err, g.indexErr) {
		t.Errorf("Rename gave the error %v, want the error of the index", err)
	}
}

func TestRenameReportsTheNotesThatFailInPathOrder(t *testing.T) {
	const river = "---\ntags: [river]\n---\n"
	g := newGarden(map[string]string{"Dock.md": river, "Ford.md": river, "Quay.md": river, "Weir.md": river})
	g.indexed["Gone.md"] = []string{"river"}
	g.refused["Quay.md"] = host.ErrStale
	g.refused["Ford.md"] = errors.New("the file is read-only")

	got, err := g.newUseCase().Rename(t.Context(), "garden", "river", "River")

	if err != nil || got.ChangedCount != 2 || len(got.Failures) != 3 {
		t.Fatalf("Rename gave %+v, %v, want 2 notes changed and 3 failed", got, err)
	}
	for i, want := range []struct{ path, text string }{
		{"Ford.md", "read-only"}, {"Gone.md", "Gone.md does not exist"}, {"Quay.md", "call again"},
	} {
		if one := got.Failures[i]; one.Path != want.path || !hasError(one.Err, want.text) {
			t.Errorf("failure %d is %+v, want %s with %q", i, one, want.path, want.text)
		}
	}
}

func TestRenameReadsTheTagsFromTheFileWhenTheIndexIsOutdated(t *testing.T) {
	g := newGarden(map[string]string{"Dock.md": "---\ntags: [Port, river]\n---\n", "Quay.md": "---\ntags: [Port]\n---\n"})
	g.indexed = map[string][]string{"Dock.md": {"river"}, "Quay.md": {"river"}}

	got, err := g.newUseCase().Rename(t.Context(), "garden", "river", "River")

	if err != nil || got.ChangedCount != 1 || len(got.Failures) != 0 {
		t.Errorf("Rename gave %+v, %v, want one note changed", got, err)
	}
	g.requireWrites(t, newWrite("Dock.md", "Port", "River"))
}

func TestRenameWritesAThousandNotesInOneCallToTheHost(t *testing.T) {
	content := map[string]string{}
	for i := range 1001 {
		content[fmt.Sprintf("Note %04d.md", i)] = "---\ntags: [river]\n---\n"
	}
	g := newGarden(content)

	got, err := g.newUseCase().Rename(t.Context(), "garden", "river", "River")
	if err != nil || got.ChangedCount != 1001 || len(got.Failures) != 0 || g.calls != 2 {
		t.Errorf("Rename gave %d notes changed, %d failures and %v in %d calls, want 1001 in two", got.ChangedCount, len(got.Failures), err, g.calls)
	}

	g = newGarden(content)
	g.answer = func(call int, results []host.FrontmatterResult) ([]host.FrontmatterResult, error) {
		if call > 1 {
			return nil, errors.New("the host stopped")
		}
		return results, nil
	}
	got, err = g.newUseCase().Rename(t.Context(), "garden", "river", "River")
	if err != nil || got.ChangedCount != 1000 || len(got.Failures) != 1 {
		t.Fatalf("Rename gave %d notes changed, %d failures and %v, want 1000 changed and one failed", got.ChangedCount, len(got.Failures), err)
	}
	if last := got.Failures[0]; last.Path != "Note 1000.md" || !hasError(last.Err, "the host stopped") {
		t.Errorf("the failure is %+v, want Note 1000.md with the error of the host", last)
	}
}
