package settings

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// pathDialog answers every picker with its configured path, and records the request.
type pathDialog struct {
	path   string
	title  string
	accept []string
}

func (d *pathDialog) ChooseFolder(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}

func (d *pathDialog) ChooseFile(_ context.Context, title, _ string, accept []string) (string, bool, error) {
	d.title, d.accept = title, accept
	return d.path, d.path != "", nil
}

func listPathPlugins() []plugin.Info {
	return []plugin.Info{{ID: "a.b", EnglishTexts: manifest.EnglishTexts{"setting.dictionary": "Dictionary"}, Settings: []plugin.Setting{
		{Key: "model", Type: "enum"},
		{Key: "dictionary", Title: "setting.dictionary", Type: manifest.SettingTypeFile, Accept: []string{".txt"}},
	}}}
}

// The picker shows the English title of the setting and the extensions it accepts, and the path chosen is written at the setting.
func TestChoosePluginPathWritesTheSetting(t *testing.T) {
	dialog := &pathDialog{path: "/home/a/letters.txt"}
	var written []settingsdomain.Setting
	choose := NewChoosePluginPath(dialog, listPathPlugins, func(content []settingsdomain.Setting) error {
		written = content
		return nil
	})
	chosen, err := choose.Execute(t.Context(), "a.b", "dictionary")
	if err != nil || !chosen.IsChosen || chosen.Path != dialog.path {
		t.Fatalf("chosen = %+v, %v", chosen, err)
	}
	if dialog.title != "Dictionary" || !slices.Equal(dialog.accept, []string{".txt"}) {
		t.Errorf("the picker showed %q, %v", dialog.title, dialog.accept)
	}
	if len(written) != 1 || !slices.Equal(written[0].Path, []string{"a.b", "dictionary"}) || written[0].JSON != `"/home/a/letters.txt"` {
		t.Errorf("written = %+v", written)
	}
}

// A closed picker writes nothing, and a setting that holds no path is not offered one.
func TestChoosePluginPathWritesNothingWithoutAPath(t *testing.T) {
	choose := NewChoosePluginPath(&pathDialog{}, listPathPlugins, func([]settingsdomain.Setting) error {
		t.Error("something was written")
		return nil
	})
	if chosen, err := choose.Execute(t.Context(), "a.b", "dictionary"); err != nil || chosen.IsChosen {
		t.Errorf("chosen = %+v, %v", chosen, err)
	}
	if _, err := choose.Execute(t.Context(), "a.b", "model"); !errors.Is(err, ErrNoPathSetting) {
		t.Errorf("err = %v, want ErrNoPathSetting", err)
	}
}
