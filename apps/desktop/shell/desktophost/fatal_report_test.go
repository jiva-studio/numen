package desktophost

import (
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// What stopped the application is reported in a window, with the state of the
// installation it found.
func TestError_MessageContainsFound(t *testing.T) {
	pos := filepath.Join(t.TempDir(), "index.db")
	cfg := container.Config{
		Paths: container.Paths{IndexPath: pos},
	}

	page, err := fatalReport{}.buildPage(cfg, container.NewCheckTextScale().Execute("appearance.textScale", 4), nil)
	if err != nil {
		t.Fatal(err)
	}
	response := string(page)

	for _, want := range []string{
		html.EscapeString(readingTheSettings), // what could not be read
		"appearance.textScale",                // which field
		">4<",                                 // what was written there
		"range",                               // what it may be
		"Write a number",                      // what to do
	} {
		if !strings.Contains(response, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
}

// An error this build has no further information about is still reported.
func TestError_AdditionalDetails(t *testing.T) {
	page, err := fatalReport{}.buildPage(container.Config{
		Paths: container.Paths{IndexPath: filepath.Join(t.TempDir(), "i.db")},
	},
		errors.New("the settings could not be read"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if response := string(page); !strings.Contains(response, "the settings could not be read") {
		t.Error("the page says nothing about what stopped it")
	}
}

// A message shown to the user must not render markup the user did not write.
func TestError_StripsMarkup(t *testing.T) {
	page, err := fatalReport{}.buildPage(container.Config{
		Paths: container.Paths{IndexPath: filepath.Join(t.TempDir(), "i.db")},
	},
		errors.New(`<script>alert("x")</script>`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "<script>") {
		t.Error("an error was written into the page as markup")
	}
}

// stopping is one state the application can stop in, and the error it stops
// with. The error is the one the state itself produces: the report is only as
// precise as what this window can distinguish.
type stopping struct {
	name string
	cfg  container.Config
	why  error
}

func getStoppings(t *testing.T) []stopping {
	t.Helper()

	corrupt := filepath.Join(t.TempDir(), "index.db")
	if err := os.WriteFile(corrupt, []byte("PK\x03\x04 not a database"), 0o644); err != nil {
		t.Fatal(err)
	}

	folder := filepath.Join(t.TempDir(), "index.db")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}

	noWrite := filepath.Join(t.TempDir(), "no-write")
	if err := os.Mkdir(noWrite, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(noWrite, 0o755); err != nil {
			t.Error(err)
		}
	})

	unreadable := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(unreadable, []byte("{ this is not JSON"), 0o644); err != nil {
		t.Fatal(err)
	}

	return []stopping{
		{
			name: "an index that is not a database",
			cfg: container.Config{
				Paths: container.Paths{IndexPath: corrupt},
			},
			why: openIndex(t, corrupt),
		},
		{
			name: "an index path that is a folder",
			cfg: container.Config{
				Paths: container.Paths{IndexPath: folder},
			},
			why: openIndex(t, folder),
		},
		{
			name: "an index folder nobody may write in",
			cfg: container.Config{
				Paths: container.Paths{IndexPath: filepath.Join(noWrite, "index.db")},
			},
			why: openIndex(t, filepath.Join(noWrite, "index.db")),
		},
		{
			name: "a settings file that is not JSON",
			cfg: container.Config{
				Paths: container.Paths{SettingsPath: unreadable},
			},
			why: read(t, unreadable),
		},
		{
			name: "a size the settings file does not take",
			cfg: container.Config{
				Paths: container.Paths{SettingsPath: unreadable},
			},
			why: container.NewCheckTextScale().Execute("appearance.textScale", 4),
		},
		{
			name: "a size the command line does not take",
			cfg:  container.Config{},
			why:  container.NewCheckTextScale().Execute("-text-scale", 4),
		},
	}
}

func openIndex(t *testing.T, path string) error {
	t.Helper()
	db, err := index.Open(t.Context(), path)
	if err == nil {
		if closeErr := db.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatalf("%s opened as an index", path)
	}
	return err
}

func read(t *testing.T, path string) error {
	t.Helper()
	target := settings.NewAppDeclaration().CreateDefaultFile()
	err := settings.NewFiles().OpenAt(path, &target)
	if err == nil {
		t.Fatalf("%s was read as settings", path)
	}
	return err
}

// Every state this window renders reports all three: what could not be opened,
// what was found, and what the user can do about it.
func TestError_RemediationGuidance(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in a folder whatever its permissions say")
	}
	for _, one := range getStoppings(t) {
		t.Run(one.name, func(t *testing.T) {
			response := getFatalReport(one.cfg, one.why)
			if response.Heading == "" {
				t.Error("the page is drawn under no heading")
			}
			if response.Sentence == "" {
				t.Error("the page says nothing about what stopped it")
			}
			if len(response.Facts) == 0 {
				t.Error("the page holds no facts about the state it found")
			}
			if response.Remedy == "" {
				t.Error("the page offers nothing to do about it")
			}
			for _, target := range response.Facts {
				if target.Content == "" {
					t.Errorf("the page holds %q with nothing beside it", target.Name)
				}
			}
		})
	}
}

// The heading names what could not be opened. The index and the user's own
// settings file are different things to repair, and neither is a vault.
func TestError_NamesUnopenedTarget(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in a folder whatever its permissions say")
	}
	want := map[string]string{
		"an index that is not a database":        openingTheIndex,
		"an index path that is a folder":         openingTheIndex,
		"an index folder nobody may write in":    openingTheIndex,
		"a settings file that is not JSON":       readingTheSettings,
		"a size the settings file does not take": readingTheSettings,
		"a size the command line does not take":  startingAtAll,
	}
	for _, one := range getStoppings(t) {
		response := getFatalReport(one.cfg, one.why)
		if response.Heading != want[one.name] {
			t.Errorf("%s is drawn under %q, want %q", one.name, response.Heading, want[one.name])
		}
		if strings.Contains(response.Heading, "vault") {
			t.Errorf("%s is drawn under a heading naming a vault", one.name)
		}
	}
}

// The two faults sqlite reports with one sentence are two states here: a
// path that is a folder is distinct from a folder without write permission.
func TestFatalReport_DistinguishesIndexFaults(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in a folder whatever its permissions say")
	}
	delta := map[string]fatalReport{}
	for _, one := range getStoppings(t) {
		delta[one.name] = getFatalReport(one.cfg, one.why)
	}

	folder, noWriteFolder := delta["an index path that is a folder"], delta["an index folder nobody may write in"]
	if folder.Sentence != "The index path is a folder." {
		t.Errorf("folder sentence = %q", folder.Sentence)
	}
	if noWriteFolder.Sentence != "The index can't be opened or created here." {
		t.Errorf("noWriteFolder sentence = %q", noWriteFolder.Sentence)
	}
	if len(noWriteFolder.Facts) != 2 || noWriteFolder.Facts[1].Name != "folder" {
		t.Errorf("noWriteFolder facts = %+v, want folder fact", noWriteFolder.Facts)
	}
	if !strings.Contains(folder.Remedy, "-index") {
		t.Errorf("a path that is a folder is answered with %q", folder.Remedy)
	}
	if !strings.Contains(noWriteFolder.Remedy, "permission") {
		t.Errorf("a folder nobody may write in is answered with %q", noWriteFolder.Remedy)
	}

	corrupt := delta["an index that is not a database"]
	if corrupt.Sentence != "This file is not a Numen index." {
		t.Errorf("corrupt sentence = %q", corrupt.Sentence)
	}

	otherOnFolder := getIndexFatalReport(container.Config{
		Paths: container.Paths{IndexPath: t.TempDir()},
	}, index.OtherOpenFailure, errors.New("other sqlite error"))
	if otherOnFolder.Sentence != "The index can't be opened." || otherOnFolder.Remedy == "" || otherOnFolder.Error != "other sqlite error" {
		t.Errorf("otherOnFolder = %+v", otherOnFolder)
	}
}

func TestGetSettingsPathResolvesConfiguredAndDefaultPaths(t *testing.T) {
	if got := getSettingsPath(container.Config{
		Paths: container.Paths{SettingsPath: "/custom/settings.json", RegistryPath: "/reg/vaults.json"},
	}); got != "/custom/settings.json" {
		t.Errorf("got %q, want /custom/settings.json", got)
	}
	if got := getSettingsPath(container.Config{
		Paths: container.Paths{RegistryPath: "/reg/vaults.json"},
	}); got != filepath.Join("/reg", "numen.json") {
		t.Errorf("got %q, want /reg/numen.json", got)
	}
	t.Setenv("XDG_CONFIG_HOME", "/cfg")
	if got := getSettingsPath(container.Config{}); got == "" {
		t.Error("expected non-empty default settings path")
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	if got := getSettingsPath(container.Config{}); got != "" {
		t.Errorf("got %q with no config or home dir, want empty", got)
	}
}

// A number a size does not accept is answered where it was written: the field in
// the file, or the flag on the command line.
func TestSizeResponse_MatchingOffset(t *testing.T) {
	file := getFatalReport(container.Config{}, container.NewCheckTextScale().Execute("appearance.textScale", 4))
	if !strings.Contains(file.Remedy, "appearance.textScale") {
		t.Errorf("a size in the file is answered with %q", file.Remedy)
	}

	line := getFatalReport(container.Config{}, container.NewCheckTextScale().Execute("-text-scale", 4))
	if !strings.Contains(line.Remedy, "-text-scale") {
		t.Errorf("a size on the command line is answered with %q", line.Remedy)
	}
}

// A vault named on the command line that the registry does not hold is reported by its name, without the Go error chain.
func TestFatalReport_UnknownVault(t *testing.T) {
	why := fmt.Errorf("open vault: %w", &vaultdomain.UnknownError{Name: "/home/someone/Notes"})
	response := getFatalReport(container.Config{}, why)

	if response.Heading != startingAtAll {
		t.Errorf("heading = %q, want %q", response.Heading, startingAtAll)
	}
	if response.Sentence != "Vault not found: /home/someone/Notes" {
		t.Errorf("sentence = %q", response.Sentence)
	}
	if !strings.Contains(response.Remedy, "-vault") {
		t.Errorf("remedy = %q, want a way to choose another vault", response.Remedy)
	}
	if response.Error != "" {
		t.Errorf("error = %q, want none", response.Error)
	}
}

// An error with no specific report keeps its text out of the sentence and in the details.
func TestFatalReport_UnknownErrorGoesToDetails(t *testing.T) {
	response := getFatalReport(container.Config{}, errors.New("open thing: broken pipe"))

	if strings.Contains(response.Sentence, "broken pipe") {
		t.Errorf("sentence = %q, want no Go error text", response.Sentence)
	}
	if response.Error != "open thing: broken pipe" {
		t.Errorf("error = %q, want the raw error", response.Error)
	}
}

// An index written by a newer Numen is reported with both versions and one instruction, and offers no rebuild.
func TestFatalReport_NewerIndex(t *testing.T) {
	why := fmt.Errorf("open vault: %w", &index.NewerIndexError{File: "/data/index.db", Found: 7, Supported: 3})
	response := getFatalReport(container.Config{}, why)

	if response.Heading != openingTheIndex {
		t.Errorf("heading = %q, want %q", response.Heading, openingTheIndex)
	}
	if response.Remedy != "Update Numen." {
		t.Errorf("remedy = %q, want only the instruction to update", response.Remedy)
	}
	var facts []string
	for _, f := range response.Facts {
		facts = append(facts, f.Content)
	}
	for _, want := range []string{"7", "3"} {
		if !slices.Contains(facts, want) {
			t.Errorf("facts %v do not hold %q", facts, want)
		}
	}
}

func TestFatalReportPage_DrawsTitleBar(t *testing.T) {
	page, err := fatalReport{}.buildPage(container.Config{}, errors.New("sample"), nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"--wails-draggable: drag", "data-close"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the report page lacks %q", want)
		}
	}
}

func TestFatalWindowOptions_DropsSystemFrame(t *testing.T) {
	got := getFatalWindowOptions("numen-cards")

	if got.Frameless == (runtime.GOOS == "darwin") {
		t.Errorf("frameless = %v on %s", got.Frameless, runtime.GOOS)
	}
	if got.Title != "numen-cards" {
		t.Errorf("title = %q, want %q", got.Title, "numen-cards")
	}
	if got.Width != 720 || got.Height != 520 {
		t.Errorf("size = %dx%d, want 720x520", got.Width, got.Height)
	}
}

func TestFatalReportPage_DrawsNoPluginAction(t *testing.T) {
	page, err := fatalReport{}.buildPage(container.Config{}, errors.New("sample"), nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, unwanted := range []string{"data-title-bar-command", "data-title-bar-more", "/plugin/"} {
		if strings.Contains(string(page), unwanted) {
			t.Errorf("the report page contains %q", unwanted)
		}
	}
	if !strings.Contains(string(page), "data-close") {
		t.Error("the report page lacks the close button of the bar")
	}
}

// A release names its version and revision on the page, so a report says which build stopped; a binary that
// records neither names none.
func TestFatalReportPage_NamesTheBuild(t *testing.T) {
	release := &debug.BuildInfo{
		Main:     debug.Module{Path: "github.com/jiva-studio/numen/apps/desktop", Version: "v0.42.0"},
		Settings: []debug.BuildSetting{{Key: "-tags", Value: "production"}, {Key: "vcs.revision", Value: "3f2c1ab9d0e4"}},
	}
	page, err := fatalReport{}.buildPage(container.Config{}, errors.New("sample"), release)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"this build", "v0.42.0", "revision", "3f2c1ab9d0e4"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the page of a release does not say %q", want)
		}
	}

	for name, info := range map[string]*debug.BuildInfo{
		"no build information": nil,
		"a development build":  {Main: debug.Module{Version: "(devel)"}},
		"no version":           {},
	} {
		if facts := getBuildFacts(info); len(facts) != 0 {
			t.Errorf("%s names %+v", name, facts)
		}
	}
}

// A settings file whose version is not a number is reported as a file to fix, as one that is not JSON.
func TestFatalReport_SettingsFieldOfTheWrongKind(t *testing.T) {
	mistyped := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(mistyped, []byte(`{"v":"one"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	response := getFatalReport(container.Config{Paths: container.Paths{SettingsPath: mistyped}}, read(t, mistyped))

	if response.Heading != readingTheSettings || response.Sentence != "The settings file is not valid JSON." {
		t.Errorf("a field of the wrong kind is reported as %q: %q", response.Heading, response.Sentence)
	}
	if want := []detail{{factSettings, mistyped}}; !slices.Equal(response.Facts, want) {
		t.Errorf("facts = %+v, want %+v", response.Facts, want)
	}
}
