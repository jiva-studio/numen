package pluginmanifest

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestListReaderTypes_ListsTheTypesTheReadersOfEnabledPluginsDeclare(t *testing.T) {
	scrolls := manifest.Reader{ID: "scrolls", ContentTypes: []domain.ContentType{"application/x-scroll", "application/x-scroll+zip"}, Rank: domain.RankDefault}
	chants := manifest.Reader{ID: "chants", ContentTypes: []domain.ContentType{"audio/*"}, Rank: domain.RankAlternate}
	hidden := manifest.Reader{ID: "hidden", ContentTypes: []domain.ContentType{"application/x-tablet"}, Rank: domain.RankDefault}
	host := &manifestHost{
		plugins: []manifest.DiscoveredPlugin{
			{Manifest: manifest.Manifest{ID: "org.example.scrolls", Frontend: &manifest.Frontend{}, Contributes: manifest.Contributes{Readers: []manifest.Reader{scrolls}}}},
			{Manifest: manifest.Manifest{ID: "org.example.off", Frontend: &manifest.Frontend{}, Contributes: manifest.Contributes{Readers: []manifest.Reader{hidden}}}},
			{Manifest: manifest.Manifest{ID: "org.example.chants", Frontend: &manifest.Frontend{}, Contributes: manifest.Contributes{Readers: []manifest.Reader{chants}}}},
		},
		disabled: map[string]bool{"org.example.off": true},
	}

	got := New(host).ListReaderTypes()

	want := []domain.ContentType{"application/x-scroll", "application/x-scroll+zip", "audio/*"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
