package plugins

import (
	"strings"
	"testing"
)

const templatesPlugin = "tools-templates"

func TestNoteFromATemplateIsOnDiskAndInTheIndex(t *testing.T) {
	const template = "Seed.template.md"
	c := startCore(t, map[string]string{
		template: "---\ntags: [seeds]\n---\nSow the {{ .title }} in May.\n",
	}, map[string]map[string]any{templatesPlugin: nil})
	var asked struct {
		Etag string `json:"etag"`
	}
	if err := c.call(t.Context(), "md.numen.tools.templates/ListFields", map[string]any{"template": template}, &asked); err != nil {
		t.Fatal(err)
	}

	var created struct {
		Path    string `json:"path"`
		Warning string `json:"warning"`
	}
	request := map[string]any{"template": template, "name": "Runner beans", "etag": asked.Etag}
	if err := c.call(t.Context(), "md.numen.tools.templates/CreateNote", request, &created); err != nil {
		t.Fatal(err)
	}

	if created.Path != "Runner beans.md" || created.Warning != "" {
		t.Fatalf("CreateNote returned %+v, want Runner beans.md without a warning", created)
	}
	if got := readNote(t, c, created.Path); !strings.Contains(got, "tags: [seeds]") || !strings.HasSuffix(got, "Sow the Runner beans in May.\n") {
		t.Errorf("the note holds %q, want the tags and the text of the template", got)
	}
	// The window opens the note as soon as the call returns, so the note is in the index without a wait.
	var found struct {
		Matches []struct {
			Note struct {
				Path string `json:"path"`
			} `json:"note"`
		} `json:"matches"`
	}
	if err := c.call(t.Context(), "numen.v1.SearchService/SearchNames", map[string]any{"query": "Runner"}, &found); err != nil {
		t.Fatal(err)
	}
	if len(found.Matches) != 1 || found.Matches[0].Note.Path != created.Path {
		t.Errorf("the search by name returned %+v, want %s", found.Matches, created.Path)
	}
}
