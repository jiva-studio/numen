package service_test

import (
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
	v := hosttest.New("garden")
	for path, content := range files {
		v.WriteFile(path, content)
	}
	app, err := service.NewApp(func(id domain.VaultID) tagcache.Vault {
		return tagcache.Vault{Frontmatter: v.With(id), Feed: v.With(id), Store: v.Store().With(id), Properties: v.With(id)}
	})
	if err != nil {
		t.Fatal(err)
	}
	return plugin{vault: v, app: app}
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
		"Quay.md": "---\ntags: [Harbour]\n---\nThe quay is of granite.\n",
		"Dock.md": "# Dock\n",
	})
	quay, dock := p.getFingerprint(t, "Quay.md"), p.getFingerprint(t, "Dock.md")

	var out service.TagAddOutput
	failure := p.callTool(t, "tag_add", `{"notes":[`+
		`{"path":"Quay.md","fingerprint":"`+quay+`","tags":["harbour","Projects/Web"]},`+
		`{"path":"Dock.md","fingerprint":"`+dock+`","tags":["#Ships"]}]}`, &out)
	if failure != "" {
		t.Fatal(failure)
	}

	p.requireContent(t, "Quay.md", "---\ntags:\n  - Harbour\n  - Projects/Web\n---\nThe quay is of granite.\n")
	if len(out.Results) != 2 || !slices.Equal(out.Results[0].Tags, []string{"Harbour", "Projects/Web"}) ||
		out.Results[0].Fingerprint != p.getFingerprint(t, "Quay.md") || !slices.Equal(out.Results[1].Tags, []string{"Ships"}) {
		t.Errorf("tag_add answered %+v, want the tags and fingerprint of each note", out.Results)
	}
	listed := p.listTags(t, `{"under":"Projects"}`)
	if len(listed.Tags) != 2 || listed.Tags[1].Tag != "Projects/Web" {
		t.Errorf("tag_list under Projects gave %+v, want Projects and Projects/Web", listed.Tags)
	}
}

func TestTagAddWithAStaleFingerprintLeavesThatNoteAndWritesTheOthers(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{
		"Quay.md": "---\ntags: [Harbour]\n---\n",
		"Dock.md": "# Dock\n",
	})
	stale := p.getFingerprint(t, "Quay.md")
	p.vault.WriteFile("Quay.md", "---\ntags: [Harbour]\n---\nRebuilt in stone.\n")
	dock := p.getFingerprint(t, "Dock.md")

	var out service.TagAddOutput
	if failure := p.callTool(t, "tag_add", `{"notes":[`+
		`{"path":"Quay.md","fingerprint":"`+stale+`","tags":["Ships"]},`+
		`{"path":"Missing.md","fingerprint":"`+dock+`","tags":["Ships"]},`+
		`{"path":"Dock.md","fingerprint":"`+dock+`","tags":["Ships"]}]}`, &out); failure != "" {
		t.Fatal(failure)
	}

	if len(out.Results) != 3 || !strings.Contains(out.Results[0].Error, "read it again") || out.Results[1].Error == "" ||
		out.Results[2].Error != "" {
		t.Errorf("tag_add answered %+v, want Quay.md stale, Missing.md failed and Dock.md written", out.Results)
	}
	p.requireContent(t, "Quay.md", "---\ntags: [Harbour]\n---\nRebuilt in stone.\n")
	p.requireContent(t, "Dock.md", "---\ntags:\n  - Ships\n---\n# Dock\n")
}

func TestTagAddRejectsMoreThanFiftyNotes(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{"Quay.md": "# Quay\n"})
	notes := make([]string, 51)
	for i := range notes {
		notes[i] = `{"path":"Quay.md","fingerprint":"` + p.getFingerprint(t, "Quay.md") + `","tags":["Ships"]}`
	}
	if failure := p.callTool(t, "tag_add", `{"notes":[`+strings.Join(notes, ",")+`]}`, nil); !strings.Contains(failure, "50") {
		t.Errorf("tag_add of 51 notes gave %q, want the limit of 50 named", failure)
	}
	p.requireContent(t, "Quay.md", "# Quay\n")
}

func TestTagRemoveRemovesTheTagsAndKeepsTheNestedOnes(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{
		"Quay.md": "---\ntitle: Quay\ntags: [Projects, Projects/Web, Harbour]\n---\nThe quay.\n",
	})

	var out service.TagRemoveOutput
	failure := p.callTool(t, "tag_remove",
		`{"path":"Quay.md","fingerprint":"`+p.getFingerprint(t, "Quay.md")+`","tags":["projects","#Harbour"]}`, &out)
	if failure != "" {
		t.Fatal(failure)
	}

	p.requireContent(t, "Quay.md", "---\ntitle: Quay\ntags:\n  - Projects/Web\n---\nThe quay.\n")
	if !slices.Equal(out.Tags, []string{"Projects/Web"}) || out.Fingerprint != p.getFingerprint(t, "Quay.md") {
		t.Errorf("tag_remove answered %+v, want Projects/Web left and the new fingerprint", out)
	}
}

func TestTagRemoveOfTheLastTagRemovesTheKey(t *testing.T) {
	p := newWritingPlugin(t, map[string]string{"Quay.md": "---\ntitle: Quay\ntags: [Harbour]\n---\nThe quay.\n"})

	var out service.TagRemoveOutput
	if failure := p.callTool(t, "tag_remove",
		`{"path":"Quay.md","fingerprint":"`+p.getFingerprint(t, "Quay.md")+`","tags":["Harbour"]}`, &out); failure != "" {
		t.Fatal(failure)
	}

	p.requireContent(t, "Quay.md", "---\ntitle: Quay\n---\nThe quay.\n")
	if out.Tags == nil || len(out.Tags) != 0 {
		t.Errorf("tag_remove answered the tags %#v, want an empty list", out.Tags)
	}
}

func TestTagRemoveRejectsATagTheNoteHasNotAndAStaleFingerprint(t *testing.T) {
	content := "---\ntags: [Harbour, Ships]\n---\n"
	p := newWritingPlugin(t, map[string]string{"Quay.md": content})
	fingerprint := p.getFingerprint(t, "Quay.md")

	failure := p.callTool(t, "tag_remove", `{"path":"Quay.md","fingerprint":"`+fingerprint+`","tags":["Ships","Wharf"]}`, nil)
	if !strings.Contains(failure, "Wharf") {
		t.Errorf("tag_remove of a tag the note has not gave %q, want Wharf named", failure)
	}
	p.vault.WriteFile("Quay.md", content+"Rebuilt.\n")
	failure = p.callTool(t, "tag_remove", `{"path":"Quay.md","fingerprint":"`+fingerprint+`","tags":["Ships"]}`, nil)
	if !strings.Contains(failure, "read it again") {
		t.Errorf("tag_remove with a stale fingerprint gave %q, want read it again", failure)
	}
	p.requireContent(t, "Quay.md", content+"Rebuilt.\n")
}
