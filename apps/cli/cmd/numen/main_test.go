package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/platform"
)

func isolateConfigEnv(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("AppData", filepath.Join(home, "appdata"))
	t.Setenv("LocalAppData", filepath.Join(home, "localappdata"))
}

func TestConfigureLocations(t *testing.T) {
	isolateConfigEnv(t)

	dir := t.TempDir()
	services := platform.NewPluginServices(platform.TargetNotes, filepath.Join(dir, "default.db"))
	base := container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(dir, "default.db"),
			SettingsPath: filepath.Join(dir, "numen.json"),
			SocketPath:   filepath.Join(dir, "serve.sock"),
		},
	}

	where := cli.Locations{
		Index:      filepath.Join(dir, "override.db"),
		Socket:     filepath.Join(dir, "override.sock"),
		Registry:   filepath.Join(dir, "vaults.json"),
		ServiceDir: filepath.Join(dir, "service"),
		SafeMode:   true,
	}

	applied, err := base.OpenApplySettings(services.Execution, services.Preferences, services.Resources).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	base = base.WithAppliedSettings(services.Execution, services.Preferences, services.Resources, applied)

	got := configureLocations(base, services.Execution, where)
	if got.IndexPath != where.Index {
		t.Errorf("IndexPath = %q, want %q", got.IndexPath, where.Index)
	}
	if got.SocketPath != where.Socket {
		t.Errorf("SocketPath = %q, want %q", got.SocketPath, where.Socket)
	}
	where.Socket = ""
	if got := configureLocations(base, services.Execution, where); got.SocketPath != base.SocketPath {
		t.Errorf("SocketPath without --socket = %q, want %q", got.SocketPath, base.SocketPath)
	}
	if got.RegistryPath != where.Registry {
		t.Errorf("RegistryPath = %q, want %q", got.RegistryPath, where.Registry)
	}
	if got.ServiceDir != where.ServiceDir {
		t.Errorf("ServiceDir = %q, want %q", got.ServiceDir, where.ServiceDir)
	}
	if !got.SafeMode {
		t.Error("SafeMode = false, want true")
	}
	if got.GetMachine() == (container.Machine{}) {
		t.Error("the configuration has no machine resolved from the settings")
	}
}

func TestMakeDeps(t *testing.T) {
	isolateConfigEnv(t)

	dir := t.TempDir()
	services := platform.NewPluginServices(platform.TargetNotes, filepath.Join(dir, "default.db"))
	cfg := container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(dir, "index.db"),
			RegistryPath: filepath.Join(dir, "vaults.json"),
			SettingsPath: filepath.Join(dir, "numen.json"),
		},
	}

	open := makeDeps(cfg, services)
	session := open(cli.Locations{
		Index:    filepath.Join(dir, "cli.db"),
		Registry: filepath.Join(dir, "vaults.json"),
	})
	if _, err := session.Close(); err != nil {
		t.Errorf("session.Close() = %v", err)
	}
}

func TestRunHelp(t *testing.T) {
	isolateConfigEnv(t)

	origArgs := os.Args
	origStdout := os.Stdout
	origStderr := os.Stderr
	t.Cleanup(func() {
		os.Args = origArgs
		os.Stdout = origStdout
		os.Stderr = origStderr
	})

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		if closeErr := outR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		if closeErr := outW.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal(err)
	}
	defer func() {
		if closeErr := outR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		if closeErr := errR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	os.Stdout = outW
	os.Stderr = errW
	os.Args = []string{"numen", "--help"}

	code := run()

	if err := outW.Close(); err != nil {
		t.Fatal(err)
	}
	if err := errW.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(outR); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(errR); err != nil {
		t.Fatal(err)
	}

	if code != 1 {
		t.Errorf("run(--help) = %d, want 1", code)
	}
}

func TestRunInvalidSettings(t *testing.T) {
	isolateConfigEnv(t)

	settingsPath, err := settings.GetPath()
	if err != nil {
		t.Fatal(err)
	}
	writeInvalidSettings(t, settingsPath)

	code, stderr := runWithStderr(t, "help")

	if code != 1 {
		t.Errorf("run() with invalid settings = %d, want 1", code)
	}
	if !strings.Contains(stderr, "numen: "+settingsPath+": ") {
		t.Errorf("stderr = %q, want the error of the settings file %s", stderr, settingsPath)
	}
}

func TestRunInvalidSettingsNextToRegistry(t *testing.T) {
	isolateConfigEnv(t)

	dir := t.TempDir()
	besideRegistry := filepath.Join(dir, "numen.json")
	writeInvalidSettings(t, besideRegistry)

	code, stderr := runWithStderr(t, "--registry", filepath.Join(dir, "vaults.json"), "help")

	if code != 1 {
		t.Errorf("run() with invalid settings beside the vault list = %d, want 1", code)
	}
	if !strings.Contains(stderr, "numen: "+besideRegistry+": ") {
		t.Errorf("stderr = %q, want the error of the settings file %s", stderr, besideRegistry)
	}
}

func writeInvalidSettings(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{invalid json"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runWithStderr(t *testing.T, args ...string) (int, string) {
	t.Helper()
	origArgs := os.Args
	origStderr := os.Stderr
	t.Cleanup(func() {
		os.Args = origArgs
		os.Stderr = origStderr
	})

	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := errR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	os.Stderr = errW
	os.Args = append([]string{"numen"}, args...)

	code := run()

	if err := errW.Close(); err != nil {
		t.Fatal(err)
	}
	stderr, err := io.ReadAll(errR)
	if err != nil {
		t.Fatal(err)
	}
	return code, string(stderr)
}

func TestResolveLocations(t *testing.T) {
	const fallback = "/default/index.db"
	cases := []struct {
		name         string
		args         []string
		wantIndex    string
		wantRegistry string
	}{
		{name: "no flags", args: []string{"help"}, wantIndex: fallback, wantRegistry: ""},
		{name: "double dash index", args: []string{"--index", "/tmp/x/index.db", "help"}, wantIndex: "/tmp/x/index.db", wantRegistry: ""},
		{name: "single dash index", args: []string{"-index", "/tmp/x/index.db", "help"}, wantIndex: "/tmp/x/index.db", wantRegistry: ""},
		{name: "equals syntax", args: []string{"--index=/tmp/x/index.db", "help"}, wantIndex: "/tmp/x/index.db", wantRegistry: ""},
		{
			name: "registry and index", args: []string{"--registry", "/tmp/x/vaults.json", "--index", "/tmp/x/index.db", "help"},
			wantIndex: "/tmp/x/index.db", wantRegistry: "/tmp/x/vaults.json",
		},
		{name: "invalid flag", args: []string{"--no-such-flag"}, wantIndex: fallback, wantRegistry: ""},
		{name: "index before an invalid flag", args: []string{"--index", "/tmp/x/index.db", "--no-such-flag"}, wantIndex: fallback, wantRegistry: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveLocations(tc.args, container.Config{Paths: container.Paths{IndexPath: fallback}})
			if got.IndexPath != tc.wantIndex || got.RegistryPath != tc.wantRegistry {
				t.Errorf("resolveLocations(%v) = index %q, registry %q, want %q, %q", tc.args, got.IndexPath, got.RegistryPath, tc.wantIndex, tc.wantRegistry)
			}
		})
	}
}

func TestRunWritesPluginHostLogNextToIndexFlag(t *testing.T) {
	isolateConfigEnv(t)
	t.Setenv("NUMEN_DEV", "")

	pluginsDir := t.TempDir()
	brokenPlugin := filepath.Join(pluginsDir, "broken")
	if err := os.MkdirAll(brokenPlugin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brokenPlugin, "manifest.json"), []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NUMEN_PLUGINS_PATH", pluginsDir)

	customDir := t.TempDir()
	customIndex := filepath.Join(customDir, "index.db")

	origArgs := os.Args
	origStdout := os.Stdout
	origStderr := os.Stderr
	t.Cleanup(func() {
		os.Args = origArgs
		os.Stdout = origStdout
		os.Stderr = origStderr
	})

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		if closeErr := outR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		if closeErr := outW.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal(err)
	}
	defer func() {
		if closeErr := outR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		if closeErr := errR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	os.Stdout = outW
	os.Stderr = errW
	os.Args = []string{"numen", "--index", customIndex, "help"}

	code := run()

	if err := outW.Close(); err != nil {
		t.Fatal(err)
	}
	if err := errW.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(outR); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(errR); err != nil {
		t.Fatal(err)
	}

	if code != 0 {
		t.Fatalf("run(--index %s help) = %d, want 0", customIndex, code)
	}

	customLogs, err := filepath.Glob(filepath.Join(customDir, "logs", "numen-*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(customLogs) != 1 {
		t.Fatalf("custom log files = %v, want 1 in %s", customLogs, filepath.Join(customDir, "logs"))
	}

	defaultIndex := platform.GetConfig().IndexPath
	defaultLogs, err := filepath.Glob(filepath.Join(filepath.Dir(defaultIndex), "logs", "numen-*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(defaultLogs) != 0 {
		t.Errorf("default log files = %v, want none", defaultLogs)
	}
}

func TestSafeModeHidesThePluginsFromTheSession(t *testing.T) {
	isolateConfigEnv(t)
	t.Setenv("NUMEN_DEV", "")
	pluginsDir := t.TempDir()
	t.Setenv("NUMEN_PLUGINS_PATH", pluginsDir)
	if err := os.MkdirAll(filepath.Join(pluginsDir, "atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"org.example.atlas","name":"Atlas","version":"1.0.0"}`
	if err := os.WriteFile(filepath.Join(pluginsDir, "atlas", "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	services := platform.NewPluginServices(platform.TargetNotes, filepath.Join(dir, "index.db"))
	base := container.Config{Paths: container.Paths{IndexPath: filepath.Join(dir, "index.db"), SettingsPath: filepath.Join(dir, "numen.json")}}

	for _, safeMode := range []bool{false, true} {
		configureLocations(base, services.Execution, cli.Locations{SafeMode: safeMode})

		listed := services.Execution.Runtime.Listing.ListPlugins()
		if want := map[bool]int{false: 1, true: 0}[safeMode]; len(listed) != want {
			t.Errorf("plugins listed with safe mode %v = %d, want %d", safeMode, len(listed), want)
		}
	}
}

func TestACommandAddsTheVaultToTheListItsCommandLineNames(t *testing.T) {
	isolateConfigEnv(t)
	dir := t.TempDir()
	services := platform.NewPluginServices(platform.TargetNotes, filepath.Join(dir, "index.db"))
	cfg := container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(dir, "index.db"),
			RegistryPath: filepath.Join(dir, "vaults.json"),
			SettingsPath: filepath.Join(dir, "numen.json"),
		},
	}
	named := filepath.Join(dir, "named.json")

	err := cli.Run(t.Context(), io.Discard, io.Discard, []string{"--registry", named, "vault", "add", t.TempDir()}, makeDeps(cfg, services))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(named); err != nil {
		t.Errorf("the vault list the command line names: %v", err)
	}
	if _, err := os.Stat(cfg.RegistryPath); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the vault list of the configuration: %v", err)
	}
}

func TestACommandWarnsOnceAboutASettingItIgnores(t *testing.T) {
	isolateConfigEnv(t)
	t.Setenv("NUMEN_DEV", "")
	t.Setenv("NUMEN_PLUGINS_PATH", t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "numen.json"), []byte(`{"v":1,"app":{"appearance":{"textScale":9}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	origStdout := os.Stdout
	os.Stdout = stdout
	t.Cleanup(func() { os.Stdout = origStdout })

	code, stderr := runWithStderr(t, "--index", filepath.Join(dir, "index.db"), "--registry", filepath.Join(dir, "vaults.json"), "help")

	if code != 0 {
		t.Errorf("run() with an ignored setting = %d, want 0", code)
	}
	warning := `numen: warning: numen.json: "app.appearance.textScale": 9 is out of range 0.8..1.75; the value is ignored` + "\n"
	if strings.Count(stderr, warning) != 1 {
		t.Errorf("stderr = %q, want %q once", stderr, warning)
	}
	if err := stdout.Close(); err != nil {
		t.Fatal(err)
	}
	printed, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	if len(printed) == 0 || strings.Contains(string(printed), "textScale") {
		t.Errorf("stdout = %q, want the help alone", printed)
	}
}
