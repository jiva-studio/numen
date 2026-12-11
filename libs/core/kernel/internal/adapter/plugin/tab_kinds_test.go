package plugin_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	pluginadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
)

type stubTabKindPlugins struct {
	infos   []plugindomain.Info
	enabled map[string]manifest.DiscoveredPlugin
}

func (s stubTabKindPlugins) GetPluginInfos() []plugindomain.Info { return s.infos }

func (s stubTabKindPlugins) GetPlugin(id string) (manifest.DiscoveredPlugin, bool) {
	found, ok := s.enabled[id]
	return found, ok
}

func TestEnabledTabKinds_ExcludesDisabledAndConflictingPlugins(t *testing.T) {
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
	host := stubTabKindPlugins{
		infos: []plugindomain.Info{
			{ID: "org.example.first"},
			{ID: "org.example.disabled"},
			{ID: "org.example.conflict"},
		},
		enabled: map[string]manifest.DiscoveredPlugin{
			"org.example.first":    first,
			"org.example.conflict": conflicting,
		},
	}

	got := (pluginadapter.EnabledTabKinds{Listing: host, Resolver: host}).ListTabKinds()
	if len(got) != 1 || got[0].PluginID != "org.example.first" || got[0].TabKind.Kind != "deck" {
		t.Fatalf("ListTabKinds() = %+v, want only org.example.first deck", got)
	}
}
