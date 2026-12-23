package service_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/service"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/tagcache"
)

func newWritingPlugin(t *testing.T, files map[string]string) plugin {
	t.Helper()
	return newPluginOverFiles(t, files, func(v *hosttest.Vault) tagcache.Files { return v })
}

func newPluginOverFiles(t *testing.T, files map[string]string, read func(v *hosttest.Vault) tagcache.Files) plugin {
	t.Helper()
	v := hosttest.New("garden")
	for path, content := range files {
		v.WriteFile(path, content)
	}
	app, err := service.NewApp(func(id domain.VaultID) tagcache.Vault {
		return tagcache.Vault{
			Frontmatter: v.With(id), Feed: v.With(id), Store: v.Store().With(id), Properties: v.With(id), Files: read(v.With(id)),
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return plugin{vault: v, app: app}
}

// editedAfterRead is a person who changes a note right after the plugin read it, before the plugin writes it.
type editedAfterRead struct {
	*hosttest.Vault
	path    string
	content string
}

func (e editedAfterRead) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	content, stat, err := e.Vault.Read(ctx, path)
	if path == e.path {
		e.WriteFile(path, e.content)
	}
	return content, stat, err
}

func newPluginEditedAfterRead(t *testing.T, files map[string]string, path, content string) plugin {
	t.Helper()
	return newPluginOverFiles(t, files, func(v *hosttest.Vault) tagcache.Files {
		return editedAfterRead{Vault: v, path: path, content: content}
	})
}

func (p plugin) getFingerprint(t *testing.T, path string) string {
	t.Helper()
	_, stat, err := p.vault.Read(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	return stat.Hash
}

func (p plugin) callTool(t *testing.T, name, arguments string, out any) string {
	t.Helper()
	res, err := p.app.Tools().InvokeTool(t.Context(), tools.Call{Name: name, Arguments: []byte(arguments), VaultID: "garden"})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetResult().GetIsError() {
		return res.GetResult().GetText()
	}
	if out != nil {
		if err := json.Unmarshal(res.GetResult().GetStructured(), out); err != nil {
			t.Fatal(err)
		}
	}
	return ""
}

func (p plugin) requireContent(t *testing.T, path, want string) {
	t.Helper()
	if got, _ := p.vault.ReadContent(path); got != want {
		t.Errorf("%s holds %q, want %q", path, got, want)
	}
}

func TestTagAddAppendsTheTagsToEachNoteAndListsThem(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{
		"Quay.md": "---\ntags: [Harbor]\n---\nThe quay is of granite.\n",
		"Dock.md": "# Dock\n",
	})

	var out service.TagAddOutput
	failure := p.callTool(t, "tag_add", `{"notes":[`+
		`{"path":"Quay.md","tags":["Harbor","Projects/Web"]},`+
		`{"path":"Dock.md","tags":["#Ships"]}]}`, &out)
	if failure != "" {
		t.Fatal(failure)
	}

	p.requireContent(t, "Quay.md", "---\ntags:\n  - Harbor\n  - Projects/Web\n---\nThe quay is of granite.\n")
	if len(out.Results) != 2 || !slices.Equal(out.Results[0].Tags, []string{"Harbor", "Projects/Web"}) ||
		out.Results[0].Fingerprint != p.getFingerprint(t, "Quay.md") || !slices.Equal(out.Results[1].Tags, []string{"Ships"}) {
		t.Errorf("tag_add answered %+v, want the tags and fingerprint of each note", out.Results)
	}
	listed := p.listTags(t, `{"under":"Projects"}`)
	if len(listed.Tags) != 2 || listed.Tags[1].Tag != "Projects/Web" {
		t.Errorf("tag_list under Projects gave %+v, want Projects and Projects/Web", listed.Tags)
	}
}

func TestTagAddKeepsTheTagsTheNoteGotJustBefore(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{"Quay.md": "---\ntags: [Harbor]\n---\n"})
	p.vault.WriteFile("Quay.md", "---\ntags: [Harbor, Ships]\n---\n")

	if failure := p.callTool(t, "tag_add", `{"notes":[{"path":"Quay.md","tags":["Wharf"]}]}`, nil); failure != "" {
		t.Fatal(failure)
	}

	p.requireContent(t, "Quay.md", "---\ntags:\n  - Harbor\n  - Ships\n  - Wharf\n---\n")
}

func TestTagAddRejectsANoteChangedDuringTheCallAndWritesTheOthers(t *testing.T) {
	edited := "---\ntags: [Harbor]\n---\nRebuilt in stone.\n"
	p := newPluginEditedAfterRead(t, map[string]string{
		"Quay.md": "---\ntags: [Harbor]\n---\n",
		"Dock.md": "# Dock\n",
		"Map.png": "png",
	}, "Quay.md", edited)

	var out service.TagAddOutput
	if failure := p.callTool(t, "tag_add", `{"notes":[`+
		`{"path":"Quay.md","tags":["Ships"]},`+
		`{"path":"Missing.md","tags":["Ships"]},`+
		`{"path":"Map.png","tags":["Ships"]},`+
		`{"path":"Dock.md","tags":["Ships"]}]}`, &out); failure != "" {
		t.Fatal(failure)
	}

	if len(out.Results) != 4 || !strings.Contains(out.Results[0].Error, "call again") || out.Results[0].Tags != nil ||
		!strings.Contains(out.Results[1].Error, "does not exist") || !strings.Contains(out.Results[2].Error, "not a note") ||
		out.Results[3].Error != "" {
		t.Errorf("tag_add answered %+v, want Quay.md changed, Missing.md and Map.png failed and Dock.md written", out.Results)
	}
	p.requireContent(t, "Quay.md", edited)
	p.requireContent(t, "Map.png", "png")
	p.requireContent(t, "Dock.md", "---\ntags:\n  - Ships\n---\n# Dock\n")
}

func TestTagAddRejectsATagTheNoteHasInAnotherCaseAndWritesTheOthers(t *testing.T) {
	quay := "---\ntags: [river]\n---\nThe quay.\n"
	p := newWritingPlugin(t, map[string]string{"Quay.md": quay, "Dock.md": "# Dock\n"})

	var out service.TagAddOutput
	if failure := p.callTool(t, "tag_add", `{"notes":[`+
		`{"path":"Quay.md","tags":["River"]},`+
		`{"path":"Dock.md","tags":["River"]}]}`, &out); failure != "" {
		t.Fatal(failure)
	}

	if len(out.Results) != 2 || !strings.Contains(out.Results[0].Error, "river") ||
		!strings.Contains(out.Results[0].Error, "tag_rename") || out.Results[0].Tags != nil ||
		out.Results[1].Error != "" || !slices.Equal(out.Results[1].Tags, []string{"River"}) {
		t.Errorf("tag_add answered %+v, want an error for Quay.md that names river and tag_rename, and Dock.md written", out.Results)
	}
	p.requireContent(t, "Quay.md", quay)
	p.requireContent(t, "Dock.md", "---\ntags:\n  - River\n---\n# Dock\n")
}

func TestTagAddWritesNoTagOfANoteThatHasOneInAnotherCase(t *testing.T) {
	quay := "---\ntags: [river]\n---\n"
	p := newWritingPlugin(t, map[string]string{"Quay.md": quay})

	var out service.TagAddOutput
	if failure := p.callTool(t, "tag_add", `{"notes":[{"path":"Quay.md","tags":["Harbor","River"]}]}`, &out); failure != "" {
		t.Fatal(failure)
	}

	if len(out.Results) != 1 || !strings.Contains(out.Results[0].Error, "river") {
		t.Errorf("tag_add answered %+v, want an error that names river", out.Results)
	}
	p.requireContent(t, "Quay.md", quay)
}

func TestTagAddOfATagTheNoteHasSucceedsWithoutAWrite(t *testing.T) {
	quay := "---\ntags: [Harbor, Ships]\n---\nThe quay.\n"
	p := newWritingPlugin(t, map[string]string{"Quay.md": quay})

	var out service.TagAddOutput
	if failure := p.callTool(t, "tag_add", `{"notes":[{"path":"Quay.md","tags":["#Ships","Harbor"]}]}`, &out); failure != "" {
		t.Fatal(failure)
	}

	p.requireContent(t, "Quay.md", quay)
	if len(out.Results) != 1 || out.Results[0].Error != "" || !slices.Equal(out.Results[0].Tags, []string{"Harbor", "Ships"}) ||
		out.Results[0].Fingerprint != p.getFingerprint(t, "Quay.md") {
		t.Errorf("tag_add answered %+v, want the tags and the fingerprint the note has", out.Results)
	}
}

func TestTagAddRejectsMoreThanFiftyNotes(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{"Quay.md": "# Quay\n"})
	notes := make([]string, 51)
	for i := range notes {
		notes[i] = `{"path":"Quay.md","tags":["Ships"]}`
	}
	if failure := p.callTool(t, "tag_add", `{"notes":[`+strings.Join(notes, ",")+`]}`, nil); !strings.Contains(failure, "50") {
		t.Errorf("tag_add of 51 notes gave %q, want the limit of 50 named", failure)
	}
	p.requireContent(t, "Quay.md", "# Quay\n")
}

func TestTagRemoveRemovesTheTagsAndKeepsTheNestedOnes(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{
		"Quay.md": "---\ntitle: Quay\ntags: [Projects, Projects/Web, Harbor]\n---\nThe quay.\n",
	})

	var out service.TagRemoveOutput
	failure := p.callTool(t, "tag_remove", `{"path":"Quay.md","tags":["projects","#Harbor"]}`, &out)
	if failure != "" {
		t.Fatal(failure)
	}

	p.requireContent(t, "Quay.md", "---\ntitle: Quay\ntags:\n  - Projects/Web\n---\nThe quay.\n")
	if !slices.Equal(out.Tags, []string{"Projects/Web"}) || out.Fingerprint != p.getFingerprint(t, "Quay.md") {
		t.Errorf("tag_remove answered %+v, want Projects/Web left and the new fingerprint", out)
	}
}

func TestTagRemoveOfTheLastTagRemovesTheKey(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{"Quay.md": "---\ntitle: Quay\ntags: [Harbor]\n---\nThe quay.\n"})

	var out service.TagRemoveOutput
	if failure := p.callTool(t, "tag_remove", `{"path":"Quay.md","tags":["Harbor"]}`, &out); failure != "" {
		t.Fatal(failure)
	}

	p.requireContent(t, "Quay.md", "---\ntitle: Quay\n---\nThe quay.\n")
	if out.Tags == nil || len(out.Tags) != 0 {
		t.Errorf("tag_remove answered the tags %#v, want an empty list", out.Tags)
	}
}

func TestTagRemoveRejectsATagTheNoteHasNot(t *testing.T) {
	content := "---\ntags: [Harbor, Ships]\n---\n"
	p := newWritingPlugin(t, map[string]string{"Quay.md": content})

	failure := p.callTool(t, "tag_remove", `{"path":"Quay.md","tags":["Ships","Wharf"]}`, nil)
	if !strings.Contains(failure, "Wharf") {
		t.Errorf("tag_remove of a tag the note has not gave %q, want Wharf named", failure)
	}
	p.requireContent(t, "Quay.md", content)
}

func TestTagRemoveRejectsANoteChangedDuringTheCall(t *testing.T) {
	edited := "---\ntags: [Harbor, Ships]\n---\nRebuilt.\n"
	p := newPluginEditedAfterRead(t, map[string]string{"Quay.md": "---\ntags: [Harbor, Ships]\n---\n"}, "Quay.md", edited)

	failure := p.callTool(t, "tag_remove", `{"path":"Quay.md","tags":["Ships"]}`, nil)
	if !strings.Contains(failure, "call again") {
		t.Errorf("tag_remove of a note changed during the call gave %q, want call again", failure)
	}
	p.requireContent(t, "Quay.md", edited)
}
