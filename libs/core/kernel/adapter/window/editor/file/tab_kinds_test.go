package file_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	filewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/file"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	pluginentries "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	pluginadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
)

// window is a window showing one vault, with nothing writing.
type window struct{ vault domain.Vault }

func (w window) GetCurrentVault() domain.Vault { return w.vault }
func (window) PublishChange(...string)         {}

// tabKinds is the tab kinds of the enabled plugins of a window.
type tabKinds []pluginentries.TabKindEntry

func (k tabKinds) ListTabKinds() []pluginentries.TabKindEntry { return k }

// notesOnly gives a note its content type and no other file one.
type notesOnly struct{}

func (notesOnly) GetContentType(path string) domain.ContentType {
	if strings.HasSuffix(path, ".md") {
		return "text/markdown"
	}
	return domain.UnknownContentType
}

func (notesOnly) ListExtensions(domain.ContentType) []string { return []string{"md"} }

func newHandler(t *testing.T, notes map[string]string, kinds tabKinds) *filewindow.Handler {
	t.Helper()
	open := window{vault: vaulttest.NewVault(t, notes)}
	choose := pluginentries.NewTabKindChoice()
	readers := vaultreader.Readers{}
	fileKinds := file.NewGetFileKinds(readers, nil)
	return filewindow.NewHandler(
		filewindow.NewFolders(
			open,
			file.NewListFolder(file.NewGetFolderEntries(readers, nil), pluginadapter.NewTabKinds(parsedHeads(notes), choose, kinds, notesOnly{}, nil)),
			file.NewListFileKinds(fileKinds, choose, kinds, notesOnly{}, nil), nil,
		),
		filewindow.NewChanges(open, open, nil, nil, nil, nil),
		nil, nil,
	)
}

func TestAPathNamesTheKindOfTabItsNoteOpensIn(t *testing.T) {
	handler := newHandler(t, map[string]string{
		"Entropy.md":    "# Entropy\n",
		"links/tide.md": "---\ntype: link\nurl: https://tides.example/mill\nmedia: plugin://org.example.links/tide.mp4\n---\n",
		"Physics.epub":  "an epub\n",
	}, tabKinds{
		{PluginID: "org.example.editor", TabKind: manifest.TabKind{Kind: "note", Title: "Note", Icon: "", When: "target.isNote", Rank: domain.RankAlternate, IsNoteEditor: false}},
		{PluginID: "org.example.viewer", TabKind: manifest.TabKind{Kind: "media", Title: "Media", Icon: "", When: "has(target.properties.media)", Rank: domain.RankDefault, IsNoteEditor: false}},
	})

	answer, err := handler.ListFileKinds(t.Context(), connect.NewRequest(&v1.ListFileKindsRequest{
		Paths: []string{"Entropy.md", "links/tide.md", "Physics.epub"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]*v1.FileKind{}
	for _, one := range answer.Msg.GetKinds() {
		kinds[one.GetPath()] = one
	}

	if got := kinds["Entropy.md"].GetTabKind(); got != "note" {
		t.Errorf("the ordinary note opens in %q, want note", got)
	}
	if got := kinds["links/tide.md"].GetTabKind(); got != "media" {
		t.Errorf("the note with media opens in %q, want media", got)
	}
	if got := kinds["Physics.epub"].GetTabKind(); got != "" {
		t.Errorf("the book opens in %q, want no tab kind", got)
	}
}

func TestAListingOfAFolderNamesTheKindOfTabEachNoteOpensIn(t *testing.T) {
	handler := newHandler(t, map[string]string{
		"links/tide.md":  "---\ntype: link\nurl: https://tides.example/mill\nmedia: plugin://org.example.links/tide.mp4\n---\n",
		"links/plain.md": "# Plain\n",
		"links/map.png":  "pixels",
	}, tabKinds{
		{PluginID: "org.example.viewer", TabKind: manifest.TabKind{Kind: "media", Title: "Media", When: "has(target.properties.media)", Rank: domain.RankDefault, IsNoteEditor: false}},
	})

	answer, err := handler.ListFiles(t.Context(), connect.NewRequest(&v1.ListFilesRequest{Path: "links"}))
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for _, one := range answer.Msg.GetEntries() {
		got[one.GetPath()] = one.GetTabKind()
	}
	if want := map[string]string{"links/tide.md": "media", "links/plain.md": "", "links/map.png": ""}; !maps.Equal(got, want) {
		t.Errorf("tab kinds %v, want %v", got, want)
	}
}

// parsedHeads is an index that holds each note as the indexer would store it.
type parsedHeads map[string]string

func (h parsedHeads) GetHeads(_ context.Context, _ domain.VaultID, paths []string) (map[string]frontmatter.Head, error) {
	out := map[string]frontmatter.Head{}
	for _, path := range paths {
		if raw, isHeld := h[path]; isHeld && strings.HasSuffix(path, ".md") {
			parsed := markdown.Parse(domain.FileStat{Path: path, Kind: domain.KindNote}, []byte(raw))
			out[path] = frontmatter.Head{Type: parsed.Type, Values: parsed.Frontmatter}
		}
	}
	return out, nil
}
