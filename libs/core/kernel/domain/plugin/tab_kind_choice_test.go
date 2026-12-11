package plugin_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func createEntry(pluginID, kind, when string, rank domain.HandlerRank) plugin.TabKindEntry {
	return plugin.TabKindEntry{
		PluginID: pluginID,
		TabKind:  manifest.TabKind{Kind: kind, Title: kind, Icon: "", When: when, Rank: rank, IsNoteEditor: false},
	}
}

func getKinds() []plugin.TabKindEntry {
	return []plugin.TabKindEntry{
		createEntry("org.example.cards", "deck", "target.noteType == 'deck'", domain.RankDefault),
		createEntry("org.example.editor", "note", "target.isNote", domain.RankAlternate),
		createEntry("org.example.viewer", "media", "has(target.properties.media) || target.noteType == 'link'", domain.RankDefault),
		createEntry("org.example.zines", "zine", "target.noteType == 'deck'", domain.RankDefault),
		createEntry("org.example.files", "files", "", domain.RankDefault),
	}
}

func TestChooseMany_OpensNotesInTheKindWhoseConditionMatches(t *testing.T) {
	choice := plugin.NewTabKindChoice()
	heads := map[string]frontmatter.Head{
		"plain.md":       {Type: domain.TypeNote, Values: map[string]any{}},
		"links/tide.md":  {Type: "link", Values: map[string]any{"url": "https://tides.example/mill"}},
		"talk.md":        {Type: domain.TypeNote, Values: map[string]any{"media": "plugin://org.example.links/talk.mp4"}},
		"decks/verbs.md": {Type: "deck", Values: map[string]any{}},
	}
	contentTypes := map[string]domain.ContentType{
		"plain.md":       "text/markdown",
		"links/tide.md":  "text/markdown",
		"talk.md":        "text/markdown",
		"decks/verbs.md": "text/markdown",
	}

	got := choice.ChooseMany(getKinds(), contentTypes, nil, heads)

	want := map[string]string{
		"plain.md":       "note",
		"links/tide.md":  "media",
		"talk.md":        "media",
		"decks/verbs.md": "deck",
	}
	for path, wantKind := range want {
		if got[path] != wantKind {
			t.Errorf("%s: kind = %q, want %q", path, got[path], wantKind)
		}
	}
}

func TestChooseMany_OmitsPathWhenNoConditionMatches(t *testing.T) {
	choice := plugin.NewTabKindChoice()
	kinds := []plugin.TabKindEntry{createEntry("org.example.cards", "deck", "target.noteType == 'deck'", domain.RankDefault)}
	heads := map[string]frontmatter.Head{"plain.md": {Type: domain.TypeNote}}
	contentTypes := map[string]domain.ContentType{"plain.md": "text/markdown"}

	got := choice.ChooseMany(kinds, contentTypes, nil, heads)

	if len(got) != 0 {
		t.Errorf("kinds = %v, want empty", got)
	}
}

func TestChooseMany_ReadsConfigWhenGiven(t *testing.T) {
	choice := plugin.NewTabKindChoice()
	kinds := []plugin.TabKindEntry{
		createEntry("org.example.viewer", "media", "target.isNote && config.org.example.viewer.isOn == true", domain.RankDefault),
	}
	heads := map[string]frontmatter.Head{"talk.md": {Type: domain.TypeNote}}
	contentTypes := map[string]domain.ContentType{"talk.md": "text/markdown"}
	on := map[string]any{"org": map[string]any{"example": map[string]any{"viewer": map[string]any{"isOn": true}}}}

	if !choice.HasConfigCondition(kinds) {
		t.Fatal("HasConfigCondition = false, want true")
	}
	if choice.HasConfigCondition(getKinds()) {
		t.Fatal("HasConfigCondition(getKinds) = true, want false")
	}
	if got := choice.ChooseMany(kinds, contentTypes, nil, heads); len(got) != 0 {
		t.Errorf("with nil config: kinds = %v, want empty", got)
	}
	if got := choice.ChooseMany(kinds, contentTypes, on, heads); got["talk.md"] != "media" {
		t.Errorf("with config on: kind = %q, want media", got["talk.md"])
	}
}

func TestListTabKinds_ExcludesConflictingPlugins(t *testing.T) {
	first := manifest.DiscoveredPlugin{
		Manifest: manifest.Manifest{
			ID: "org.example.first",
			Contributes: manifest.Contributes{
				TabKinds: []manifest.TabKind{{Kind: "deck", When: "target.isNote", Rank: domain.RankDefault}},
			},
		},
	}
	conflicting := manifest.DiscoveredPlugin{
		Manifest: manifest.Manifest{
			ID: "org.example.conflict",
			Contributes: manifest.Contributes{
				TabKinds: []manifest.TabKind{
					{Kind: "deck", When: "target.isNote", Rank: domain.RankDefault},
					{Kind: "extra", When: "target.isNote", Rank: domain.RankDefault},
				},
			},
		},
	}

	got := plugin.ListTabKinds([]manifest.DiscoveredPlugin{first, conflicting})
	if len(got) != 1 || got[0].PluginID != "org.example.first" || got[0].TabKind.Kind != "deck" {
		t.Fatalf("ListTabKinds() = %+v, want only org.example.first deck", got)
	}
}
