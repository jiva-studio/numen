package pluginhelp_test

import (
	"errors"
	"io/fs"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhelp"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type installed struct {
	plugins []manifest.DiscoveredPlugin
	enabled []string
	texts   map[string]string
}

func (i installed) ListPlugins() []manifest.DiscoveredPlugin { return i.plugins }

func (i installed) IsPluginEnabled(id string) bool { return slices.Contains(i.enabled, id) }

func (i installed) ReadHelpFile(from manifest.DiscoveredPlugin, file string) (string, error) {
	text, isThere := i.texts[from.Manifest.ID+"/"+file]
	if !isThere {
		return "", fs.ErrNotExist
	}
	return text, nil
}

func createInstalled() installed {
	topic := func(id, file string, targets ...string) manifest.HelpTopic {
		return manifest.HelpTopic{ID: id, Title: "Title of " + id, Description: "About " + id, File: file, Targets: targets}
	}
	return installed{
		enabled: []string{"org.example.tides"},
		plugins: []manifest.DiscoveredPlugin{
			{
				Manifest: manifest.Manifest{ID: "org.example.birds", Name: "plugin.name", Contributes: manifest.Contributes{
					Help: manifest.HelpTopics{topic("nests", "help/nests.md")},
				}},
				EnglishTexts: manifest.EnglishTexts{"plugin.name": "Birds"},
			},
			{Manifest: manifest.Manifest{ID: "org.example.tides", Name: "Tides", Contributes: manifest.Contributes{
				Help: manifest.HelpTopics{
					topic("ports", "help/desktop/ports.md", "desktop.notes"),
					topic("ports", "help/mobile/ports.md", "mobile.notes"),
					topic("lost", "help/lost.md"),
				},
			}}},
		},
		texts: map[string]string{
			"org.example.birds/help/nests.md":         "Nests.",
			"org.example.tides/help/desktop/ports.md": "Click a port.",
			"org.example.tides/help/mobile/ports.md":  "Tap a port.",
		},
	}
}

func TestListTopicsNamesEveryInstalledPlugin(t *testing.T) {
	host := createInstalled()

	got := pluginhelp.NewListTopics(host, host, "desktop.notes").Execute(t.Context())

	want := []plugin.HelpTopic{
		{PluginID: "org.example.birds", PluginName: "Birds", ID: "nests", Title: "Title of nests", Description: "About nests"},
		{PluginID: "org.example.tides", PluginName: "Tides", ID: "ports", Title: "Title of ports", Description: "About ports", IsEnabled: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("topics %+v, want %+v", got, want)
	}
}

func TestReadTopicReturnsTheTextForTheApplication(t *testing.T) {
	host := createInstalled()

	for target, want := range map[string]string{"desktop.notes": "Click a port.", "mobile.notes": "Tap a port."} {
		got, err := pluginhelp.NewReadTopic(host, host, target).Execute(t.Context(), "org.example.tides", "ports")

		if err != nil || got.Text != want || !got.Topic.IsEnabled {
			t.Errorf("%s: read %+v and %v, want %q", target, got, err, want)
		}
	}
}

func TestReadTopicMarksADisabledPlugin(t *testing.T) {
	host := createInstalled()

	got, err := pluginhelp.NewReadTopic(host, host, "desktop.notes").Execute(t.Context(), "org.example.birds", "nests")

	if err != nil || got.Text != "Nests." || got.Topic.IsEnabled {
		t.Errorf("read %+v and %v", got, err)
	}
}

func TestReadTopicRejectsWhatNoPluginHas(t *testing.T) {
	host := createInstalled()
	read := pluginhelp.NewReadTopic(host, host, "desktop.notes")

	for _, one := range [][2]string{{"org.example.tides", "lost"}, {"org.example.tides", "nests"}, {"org.example.none", "ports"}} {
		if _, err := read.Execute(t.Context(), one[0], one[1]); !errors.Is(err, plugin.ErrNoHelpTopic) {
			t.Errorf("%v: %v, want ErrNoHelpTopic", one, err)
		}
	}
}
