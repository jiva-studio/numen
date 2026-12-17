package settings_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const (
	onDeviceSource = "md.numen.engines.embeddings"
	remoteSource   = "md.numen.connections.compute"
)

// installedSources is the registry of an installation with both sources installed.
var installedSources = settings.BuildSearchSourceRegistry(func() manifest.SettingOptions {
	return manifest.SettingOptions{{Value: remoteSource, Title: "Numen Compute"}, {Value: onDeviceSource, Title: "Vector Embeddings"}}
})

func readSearchSource(t *testing.T, app string) settings.File {
	t.Helper()
	file, err := settings.NewStore(settings.NewFiles(), func() (string, error) { return write(t, `{"app": `+app+`}`), nil },
		declaredSettings, installedSources.GetNames()).ReadCheckedFile()
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func TestTheSearchSourceIsTheOnDeviceSourceUntilOneIsChosen(t *testing.T) {
	file := readSearchSource(t, `{}`)

	if got := file.Search.GetSourcePlugin(); got != onDeviceSource {
		t.Errorf("the source is %q, want %q", got, onDeviceSource)
	}
}

func TestAChosenSearchSourceIsRead(t *testing.T) {
	file := readSearchSource(t, `{"search": {"source": "`+remoteSource+`"}}`)

	if got := file.Search.GetSourcePlugin(); got != remoteSource {
		t.Errorf("the source is %q, want %q", got, remoteSource)
	}
}

func TestTheChoiceOfNoSearchSourceNamesNoPlugin(t *testing.T) {
	file := readSearchSource(t, `{"search": {"source": "none"}}`)

	if got := file.Search.GetSourcePlugin(); got != "" {
		t.Errorf("the source is %q, want none", got)
	}
}

func TestASearchSourceThatIsNotInstalledReadsAsTheDefault(t *testing.T) {
	file := readSearchSource(t, `{"search": {"source": "md.numen.removed"}}`)

	if got := file.Search.GetSourcePlugin(); got != onDeviceSource {
		t.Errorf("the source is %q, want the default %q", got, onDeviceSource)
	}
	if len(file.Header.Notices) != 1 {
		t.Errorf("notices %q, want one about the source", file.Header.Notices)
	}
}

func TestTheSearchSourcesOfferNoneAndEveryInstalledSource(t *testing.T) {
	options, found := installedSources(settingsdomain.RegistrySearchSources)

	if !found {
		t.Fatal("the registry of search sources is unknown")
	}
	values := make([]string, 0, len(options))
	for _, one := range options {
		values = append(values, one.Value)
	}
	if want := []string{"none", remoteSource, onDeviceSource}; !slices.Equal(values, want) {
		t.Errorf("options %v, want %v", values, want)
	}
}

func TestTheChoiceOfNoSearchSourceIsReadBackFromTheFile(t *testing.T) {
	path := write(t, `{}`)
	store := settings.NewStore(settings.NewFiles(), func() (string, error) { return path, nil }, declaredSettings, installedSources.GetNames())

	if err := store.Write([]settingsdomain.Setting{{Path: []string{"app", "search", "source"}, JSON: `"none"`}}); err != nil {
		t.Fatal(err)
	}
	file, err := store.ReadCheckedFile()
	if err != nil {
		t.Fatal(err)
	}
	if got := file.Search.GetSourcePlugin(); got != "" {
		t.Errorf("the source read back is %q, want none", got)
	}
}
