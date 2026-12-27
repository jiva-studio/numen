package service_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/service"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/tagcache"
)

type plugin struct {
	vault  *testsupport.Garden
	folder testsupport.Folder
	app    *service.App
}

func newPlugin(t *testing.T, values map[string]any) plugin {
	t.Helper()
	garden, folder := testsupport.NewGarden(values), testsupport.Folder{}
	return newPluginOver(t, garden, folder, folder)
}

func newPluginOver(t *testing.T, garden *testsupport.Garden, folder testsupport.Folder, store tagcache.Store) plugin {
	t.Helper()
	app, err := service.NewApp(func(id domain.VaultID) tagcache.Vault {
		if id != "garden" {
			t.Errorf("the plugin opened the vault %q", id)
		}
		return tagcache.Vault{Frontmatter: garden, Feed: garden, Store: store, Properties: garden, Files: garden}
	})
	if err != nil {
		t.Fatal(err)
	}
	return plugin{vault: garden, folder: folder, app: app}
}

func (p plugin) listTags(t *testing.T, input string) service.TagListOutput {
	t.Helper()
	res, err := p.app.Tools().InvokeTool(t.Context(), tools.Call{Name: "tag_list", Arguments: []byte(input), VaultID: "garden"})
	if err != nil {
		t.Fatal(err)
	}
	result := res.GetResult()
	if result == nil || result.IsError {
		t.Fatalf("tag_list answered %+v", res)
	}
	raw := result.Structured
	if len(raw) == 0 {
		raw = []byte(result.Text)
	}
	var out service.TagListOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTagListReturnsTheTreeWithTheNotesOfEachTag(t *testing.T) {
	p := newPlugin(t, map[string]any{
		"a.md": []any{"Projects/Web", "#projects"},
		"b.md": "projects/web/api",
		"c.md": []any{"River"},
		"d.md": nil,
	})

	got := p.listTags(t, `{}`)

	want := []service.TagEntry{
		{Tag: "Projects", Name: "Projects", Depth: 0, Count: 2},
		{Tag: "Projects/Web", Name: "Web", Depth: 1, Count: 2},
		{Tag: "Projects/Web/api", Name: "api", Depth: 2, Count: 1},
		{Tag: "River", Name: "River", Depth: 0, Count: 1},
	}
	if !slices.Equal(got.Tags, want) {
		t.Errorf("tags = %+v\nwant %+v", got.Tags, want)
	}
}

func TestTagListWithATagListsOnlyThatTagAndItsNestedTags(t *testing.T) {
	p := newPlugin(t, map[string]any{"a.md": []any{"Projects/Web", "River"}})

	got := p.listTags(t, `{"under":"projects"}`)

	want := []service.TagEntry{{Tag: "Projects", Name: "Projects", Depth: 0, Count: 1}, {Tag: "Projects/Web", Name: "Web", Depth: 1, Count: 1}}
	if !slices.Equal(got.Tags, want) {
		t.Errorf("tags = %+v", got.Tags)
	}
}

func (p plugin) deliver(t *testing.T, event string) {
	t.Helper()
	if err := p.app.HandleEvent(t.Context(), event); err != nil {
		t.Fatal(err)
	}
}

func TestAFilesChangedEventReadsTheChangedTagsWithoutATrigger(t *testing.T) {
	p := newPlugin(t, map[string]any{"a.md": "river", "b.md": "river"})
	p.deliver(t, "onFilesChanged:garden")
	if stored := string(p.folder[tagcache.FileName]); !strings.Contains(stored, "river") {
		t.Fatalf("the first event stored %s", stored)
	}

	p.vault.SetTags("a.md", "lake")
	p.deliver(t, "onFilesChanged:garden")

	stored := string(p.folder[tagcache.FileName])
	if !strings.Contains(stored, "lake") || strings.Count(stored, "river") != 1 {
		t.Errorf("the event stored %s", stored)
	}
}

func TestAnEventOfAnotherKindReadsNothing(t *testing.T) {
	p := newPlugin(t, map[string]any{"a.md": "river"})
	p.deliver(t, "onIndexChanged:garden")
	if len(p.folder) != 0 {
		t.Errorf("an onIndexChanged event stored %v", p.folder)
	}
}

func TestTagListErrors(t *testing.T) {
	p := newPlugin(t, map[string]any{"a.md": []any{"river"}})

	res, err := p.app.Tools().InvokeTool(t.Context(), tools.Call{Name: "tag_list", Arguments: []byte(`{}`), VaultID: ""})
	if err != nil {
		t.Fatal(err)
	}
	if !res.GetResult().GetIsError() || !strings.Contains(res.GetResult().GetText(), "the call names no vault") {
		t.Fatalf("empty vault result = %+v, want error naming no vault", res.GetResult())
	}

	p.vault.Err = errors.New("the host is not answering")
	res, err = p.app.Tools().InvokeTool(t.Context(), tools.Call{Name: "tag_list", Arguments: []byte(`{}`), VaultID: "garden"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.GetResult().GetIsError() {
		t.Fatalf("failing frontmatter result = %+v, want error", res.GetResult())
	}
}
