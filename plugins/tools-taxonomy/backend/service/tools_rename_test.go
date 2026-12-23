package service_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/service"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/tagcache"
)

func (p plugin) renameTag(t *testing.T, from, to string) service.TagRenameOutput {
	t.Helper()
	var out service.TagRenameOutput
	if failure := p.callTool(t, "tag_rename", fmt.Sprintf(`{"from":%q,"to":%q}`, from, to), &out); failure != "" {
		t.Fatal(failure)
	}
	return out
}

func requireRenamed(t *testing.T, got service.TagRenameOutput, changedCount int, isMerged bool) {
	t.Helper()
	if got.ChangedCount != changedCount || got.IsMerged != isMerged || got.Failures == nil || len(got.Failures) != 0 {
		t.Errorf("tag_rename answered %+v, want %d notes changed, isMerged %t and an empty list of failures", got, changedCount, isMerged)
	}
}

func TestTagRenameChangesTheCaseOfEverySpelling(t *testing.T) {
	renamed := "---\ntags: [River, Port]\n---\n"
	untagged := "---\ntags: [Riverside]\n---\nA river.\n"
	for _, from := range []string{"river", "River"} {
		p := newWritingPlugin(t, map[string]string{
			"Delta.md": "---\ntitle: Delta\ntags: [Port, river]\n---\nThe delta.\n",
			"Ford.md":  "---\ntags: RIVER\n---\n",
			"Quay.md":  renamed,
			"Dock.md":  untagged,
		})

		got := p.renameTag(t, from, "River")

		requireRenamed(t, got, 2, false)
		p.requireContent(t, "Delta.md", "---\ntitle: Delta\ntags:\n  - Port\n  - River\n---\nThe delta.\n")
		p.requireContent(t, "Ford.md", "---\ntags:\n  - River\n---\n")
		p.requireContent(t, "Quay.md", renamed)
		p.requireContent(t, "Dock.md", untagged)
		if listed := p.listTags(t, `{"under":"river"}`); len(listed.Tags) != 1 || listed.Tags[0].Tag != "River" || listed.Tags[0].Count != 3 {
			t.Errorf("tag_list after the rename from %s gave %+v, want River with 3 notes", from, listed.Tags)
		}
	}
}

func TestTagRenameMovesTheNestedTagsOfATagNoNoteHasItself(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{"Site.md": "---\ntags: [Projects/Web, ProjectsOld]\n---\n"})

	got := p.renameTag(t, "Projects", "Work")

	requireRenamed(t, got, 1, false)
	p.requireContent(t, "Site.md", "---\ntags:\n  - Work/Web\n  - ProjectsOld\n---\n")
}

func TestTagRenameReportsAMergeWithATagOfTheVault(t *testing.T) {
	for name, c := range map[string]struct {
		other    string
		isMerged bool
	}{
		"a note has the new name":                  {other: "Work", isMerged: true},
		"a note has the new name in another case":  {other: "work", isMerged: true},
		"a note has a tag nested under the name":   {other: "Work/Api", isMerged: true},
		"a note has a tag that begins the same":    {other: "Workshop", isMerged: false},
		"a note has only a tag that is moved also": {other: "Projects/Work", isMerged: false},
	} {
		p := newWritingPlugin(t, map[string]string{
			"Site.md":  "---\ntags: [Projects]\n---\n",
			"Other.md": "---\ntags: [" + c.other + "]\n---\n",
		})

		if got := p.renameTag(t, "Projects", "Work"); got.IsMerged != c.isMerged || got.ChangedCount == 0 {
			t.Errorf("%s: tag_rename answered %+v, want isMerged %t", name, got, c.isMerged)
		}
	}
}

func TestTagRenameKeepsOneTagInANoteWithBoth(t *testing.T) {
	work := "---\ntags: [Work]\n---\n"
	p := newWritingPlugin(t, map[string]string{
		"Site.md": "---\ntags: [Work, Port, Projects]\n---\n",
		"Plan.md": work,
	})

	got := p.renameTag(t, "Projects", "Work")

	requireRenamed(t, got, 1, true)
	p.requireContent(t, "Site.md", "---\ntags:\n  - Work\n  - Port\n---\n")
	p.requireContent(t, "Plan.md", work)
}

func TestTagRenameToANestedNameRenamesOnce(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{"Site.md": "---\ntags: [Projects, Projects/Web]\n---\n"})

	got := p.renameTag(t, "Projects", "Projects/Old")

	requireRenamed(t, got, 1, false)
	p.requireContent(t, "Site.md", "---\ntags:\n  - Projects/Old\n  - Projects/Old/Web\n---\n")
}

func TestTagRenameToTheSpellingEveryNoteHasWritesNothing(t *testing.T) {
	content := "---\ntags: [River, Port]\n---\n"
	p := newWritingPlugin(t, map[string]string{"Quay.md": content})

	got := p.renameTag(t, "River", "River")

	requireRenamed(t, got, 0, false)
	p.requireContent(t, "Quay.md", content)
}

func TestTagRenameRejectsAnUnknownTagAndAnEmptyName(t *testing.T) {
	content := "---\ntags: [River]\n---\n"
	p := newWritingPlugin(t, map[string]string{"Quay.md": content})

	for _, c := range []struct{ from, to, want string }{
		{from: "Riv", to: "Lake", want: "Riv"},
		{from: "", to: "Lake", want: "from is required"},
		{from: " # / ", to: "Lake", want: "from is required"},
		{from: "River", to: "", want: "to is required"},
		{from: "River", to: "#", want: "to is required"},
	} {
		failure := p.callTool(t, "tag_rename", fmt.Sprintf(`{"from":%q,"to":%q}`, c.from, c.to), nil)
		if !strings.Contains(failure, c.want) {
			t.Errorf("tag_rename of %q to %q gave the error %q, want %q in it", c.from, c.to, failure, c.want)
		}
	}
	p.requireContent(t, "Quay.md", content)
}

func TestTagRenameNamesTheNotesThatFailAndWritesTheOthers(t *testing.T) {
	locked := "---\ntags: [river]\n---\nLocked.\n"
	edited := "---\ntags: [river]\n---\nRebuilt in stone.\n"
	p := newPluginEditedAfterRead(t, map[string]string{
		"Dock.md": "---\ntags: [river]\n---\n",
		"Ford.md": locked,
		"Quay.md": "---\ntags: [river]\n---\n",
		"Weir.md": "---\ntags: [river]\n---\n",
	}, "Quay.md", edited)
	p.vault.RefuseWriting("Ford.md", errors.New("the file is read-only"))

	got := p.renameTag(t, "river", "River")

	if got.ChangedCount != 2 || len(got.Failures) != 2 ||
		got.Failures[0].Path != "Ford.md" || !strings.Contains(got.Failures[0].Error, "read-only") ||
		got.Failures[1].Path != "Quay.md" || !strings.Contains(got.Failures[1].Error, "call again") {
		t.Errorf("tag_rename answered %+v, want 2 notes changed and Ford.md and Quay.md failed", got)
	}
	p.requireContent(t, "Ford.md", locked)
	p.requireContent(t, "Quay.md", edited)
	p.requireContent(t, "Dock.md", "---\ntags:\n  - River\n---\n")
	p.requireContent(t, "Weir.md", "---\ntags:\n  - River\n---\n")
}

// editedBeforeRead is a person whose change of a note the index does not have when the plugin reads the note.
type editedBeforeRead struct {
	*hosttest.Vault
	path    string
	content string
}

func (e editedBeforeRead) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if path == e.path {
		e.WriteFile(path, e.content)
	}
	return e.Vault.Read(ctx, path)
}

func TestTagRenameReadsTheTagsFromTheFileWhenTheIndexIsOutdated(t *testing.T) {
	for name, c := range map[string]struct {
		edited, want string
		changedCount int
	}{
		"the file has another tag too": {
			edited: "---\ntags: [Port, river]\n---\n", want: "---\ntags:\n  - Port\n  - River\n---\n", changedCount: 2,
		},
		"the file no longer has the tag": {edited: "---\ntags: [Port]\n---\n", want: "---\ntags: [Port]\n---\n", changedCount: 1},
	} {
		files := map[string]string{"Dock.md": "---\ntags: [river]\n---\n", "Quay.md": "---\ntags: [river]\n---\n"}
		p := newPluginOverFiles(t, files, func(v *hosttest.Vault) tagcache.Files {
			return editedBeforeRead{Vault: v, path: "Quay.md", content: c.edited}
		})

		got := p.renameTag(t, "river", "River")

		if got.ChangedCount != c.changedCount || len(got.Failures) != 0 {
			t.Errorf("%s: tag_rename answered %+v, want %d notes changed and no failure", name, got, c.changedCount)
		}
		p.requireContent(t, "Quay.md", c.want)
	}
}

// limitedWriter writes frontmatter as the host does: a call with more than 1000 notes is an error. Every call after
// the first failAfter ones is an error too, unless failAfter is 0.
type limitedWriter struct {
	*hosttest.Vault
	failAfter int
	callCount *int
}

func (w limitedWriter) WriteFrontmatter(ctx context.Context, writes []host.FrontmatterWrite) ([]host.FrontmatterResult, error) {
	*w.callCount++
	if len(writes) > 1000 {
		return nil, fmt.Errorf("too many notes: %d", len(writes))
	}
	if w.failAfter > 0 && *w.callCount > w.failAfter {
		return nil, errors.New("the host stopped")
	}
	return w.Vault.WriteFrontmatter(ctx, writes)
}

func newLargePlugin(t *testing.T, failAfter int) plugin {
	t.Helper()
	v := hosttest.New("garden")
	for i := range 1001 {
		v.WriteFile(fmt.Sprintf("Note %04d.md", i), "---\ntags: [river]\n---\n")
	}
	callCount := new(int)
	app, err := service.NewApp(func(id domain.VaultID) tagcache.Vault {
		vault := v.With(id)
		return tagcache.Vault{
			Frontmatter: vault, Feed: vault, Store: v.Store().With(id), Files: vault,
			Properties: limitedWriter{Vault: vault, failAfter: failAfter, callCount: callCount},
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return plugin{vault: v, app: app}
}

func TestTagRenameWritesMoreNotesThanTheLimitOfOneHostCall(t *testing.T) {
	p := newLargePlugin(t, 0)

	got := p.renameTag(t, "river", "River")

	requireRenamed(t, got, 1001, false)
	p.requireContent(t, "Note 0000.md", "---\ntags:\n  - River\n---\n")
	p.requireContent(t, "Note 1000.md", "---\ntags:\n  - River\n---\n")
}

func TestTagRenameReportsTheChangedNotesWhenALaterHostCallFails(t *testing.T) {
	p := newLargePlugin(t, 1)

	got := p.renameTag(t, "river", "River")

	if got.ChangedCount == 0 || got.ChangedCount+len(got.Failures) != 1001 ||
		!slices.ContainsFunc(got.Failures, func(one service.TagRenameFailure) bool {
			return one.Path == "Note 1000.md" && strings.Contains(one.Error, "the host stopped")
		}) {
		t.Errorf("tag_rename answered %d notes changed and %d failures, want the notes of the first call changed and the rest failed with the reason",
			got.ChangedCount, len(got.Failures))
	}
}
