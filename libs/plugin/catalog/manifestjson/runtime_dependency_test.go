package manifestjson_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

func TestManifestDeclaresARuntimeAsADependency(t *testing.T) {
	m, err := manifestjson.Read(strings.NewReader(`{"id":"a.b","name":"A","version":"1.0.0","backend":{"entrypoint":"bin/a"},
		"dependencies":[{"id":"sample-runtime","kind":"runtime","environment":["GPU_*","LIB_PATH"]}]}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(m.Dependencies.GetEnvironment(), []string{"GPU_*", "LIB_PATH"}) {
		t.Errorf("environment = %v, want [GPU_* LIB_PATH]", m.Dependencies.GetEnvironment())
	}
	got := m.Dependencies.GetRequirements(m.Settings, "/p", nil)
	if len(got) != 1 || got[0].Kind != manifest.DependencyKindRuntime || got[0].PluginDir != "/p" {
		t.Errorf("requirements = %+v", got)
	}
}

func TestAPluginThatDeclaresARuntimeHasABackendToRunIt(t *testing.T) {
	_, err := manifestjson.Read(strings.NewReader(`{"id":"a.b","name":"A","version":"1.0.0","dependencies":[{"id":"sample-runtime","kind":"runtime"}]}`))
	if !errors.Is(err, manifest.ErrNoBackend) {
		t.Errorf("error = %v, want ErrNoBackend", err)
	}
}

func TestARuntimeIsFetchedFromTheSourceOfThePlatform(t *testing.T) {
	sum, member := strings.Repeat("a", 64), strings.Repeat("b", 64)
	m, err := manifestjson.Read(strings.NewReader(`{"id":"a.b","name":"A","version":"1.0.0","backend":{"entrypoint":"bin/a"},
		"dependencies":[{"id":"lib","kind":"runtime","sources":[
			{"platform":"linux/amd64","sourceUrls":["https://a.org/l.tgz","https://b.org/l.tgz"],"checksumSha256":"` + sum + `","archiveMember":"lib.so","memberSha256":"` + member + `"},
			{"platform":"windows/amd64","sourceUrl":"https://example.com/windows.zip","checksumSha256":"` + sum + `","archiveMember":"lib.dll","memberSha256":"` + member + `"}],
			"search":["/opt/lib/lib.so*"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	req := m.Dependencies.GetRequirements(m.Settings, "/p", nil)[0]
	linuxSource, ok := req.GetSource("linux", "amd64")
	if !ok || linuxSource.SourceURL != "https://a.org/l.tgz" || !slices.Equal(linuxSource.GetURLs(), []string{"https://a.org/l.tgz", "https://b.org/l.tgz"}) {
		t.Errorf("linux source = %+v, %v", linuxSource, ok)
	}
	source, ok := req.GetSource("windows", "amd64")
	if !ok || source.SourceURL != "https://example.com/windows.zip" || source.ArchiveMember != "lib.dll" || source.MemberSHA256 != member {
		t.Errorf("windows source = %+v, %v", source, ok)
	}
	if _, ok := req.GetSource("darwin", "arm64"); ok {
		t.Error("a platform the sources do not name has a source")
	}
	if !slices.Equal(req.Search, []string{"/opt/lib/lib.so*"}) {
		t.Errorf("search = %v", req.Search)
	}
}

func TestAManifestRejectsAnInvalidPlatformSource(t *testing.T) {
	sum := strings.Repeat("a", 64)
	linux := `{"platform":"linux/amd64","sourceUrl":"https://example.com/y","checksumSha256":"` + sum + `"`
	for name, dependency := range map[string]string{
		"sources and sourceUrl":     `{"id":"x","kind":"runtime","sourceUrl":"https://example.com/x","checksumSha256":"` + sum + `","sources":[` + linux + `}]}`,
		"sources and sourceUrls":    `{"id":"x","kind":"runtime","sourceUrls":["https://example.com/x"],"checksumSha256":"` + sum + `","sources":[` + linux + `}]}`,
		"sourceUrl and sourceUrls":  `{"id":"x","kind":"runtime","sources":[` + linux + `,"sourceUrls":["https://example.com/z"]}]}`,
		"no platform":               `{"id":"x","kind":"runtime","sources":[{"sourceUrl":"https://example.com/y","checksumSha256":"` + sum + `"}]}`,
		"platform not os/arch":      `{"id":"x","kind":"runtime","sources":[{"platform":"linux","sourceUrl":"https://example.com/y","checksumSha256":"` + sum + `"}]}`,
		"platform twice":            `{"id":"x","kind":"runtime","sources":[` + linux + `},` + linux + `}]}`,
		"http source":               `{"id":"x","kind":"runtime","sources":[{"platform":"linux/amd64","sourceUrl":"http://example.com/y","checksumSha256":"` + sum + `"}]}`,
		"http mirror in sourceUrls": `{"id":"x","kind":"runtime","sources":[{"platform":"linux/amd64","sourceUrls":["https://a.org/y","http://b.org/y"],"checksumSha256":"` + sum + `"}]}`,
		"member without sha256":     `{"id":"x","kind":"runtime","sources":[` + linux + `,"archiveMember":"lib.so"}]}`,
		"sha256 without member":     `{"id":"x","kind":"runtime","sources":[` + linux + `,"memberSha256":"` + sum + `"}]}`,
		"variable with a space":     `{"id":"x","kind":"runtime","environment":["GPU PATH"]}`,
		"star inside a variable":    `{"id":"x","kind":"runtime","environment":["GPU_*_PATH"]}`,
		"empty search pattern":      `{"id":"x","kind":"runtime","search":[""]}`,
	} {
		_, err := manifestjson.Read(strings.NewReader(`{"id":"a.b","name":"A","version":"1.0.0","backend":{"entrypoint":"bin/a"},"dependencies":[` + dependency + `]}`))
		if !errors.Is(err, manifest.ErrInvalidDependency) {
			t.Errorf("%s: err = %v, want ErrInvalidDependency", name, err)
		}
	}
}

// A runtime that one option provisions is fetched only under that option, and its variables reach the process
// under every option, since the process takes a new value without a new start.
func TestARuntimeOfOneOptionPassesItsVariablesUnderEveryOption(t *testing.T) {
	m, err := manifestjson.Read(strings.NewReader(`{"id":"a.b","name":"A","version":"1.0.0","backend":{"entrypoint":"bin/a"},
		"dependencies":[{"id":"sample-runtime","kind":"runtime","environment":["LIB_PATH"]}],
		"settings":[{"key":"source","type":"enum","title":"Source","default":"local","options":[
			{"value":"local","title":"Local","dependencies":["sample-runtime"]},{"value":"remote","title":"Remote"}]}]}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := m.Dependencies.GetRequirements(m.Settings, "/p", map[string]any{"source": "remote"}); len(got) != 0 {
		t.Errorf("requirements under remote = %+v, want none", got)
	}
	if got := m.Dependencies.GetRequirements(m.Settings, "/p", map[string]any{"source": "local"}); len(got) != 1 || got[0].ID != "sample-runtime" {
		t.Errorf("requirements under local = %+v, want the runtime", got)
	}
	if !slices.Equal(m.Dependencies.GetEnvironment(), []string{"LIB_PATH"}) {
		t.Errorf("environment = %v, want [LIB_PATH]", m.Dependencies.GetEnvironment())
	}
}
