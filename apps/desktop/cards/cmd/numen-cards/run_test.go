package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jiva-studio/numen/apps/desktop/shell/shutdown"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/platform"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

// argsOfMain is the variable under which a test hands its own binary the arguments of a run of main in a process
// of its own.
const argsOfMain = "NUMEN_TEST_CARDS_MAIN_ARGS"

func runMain(t *testing.T, complaints io.Writer, args ...string) string {
	t.Helper()
	origArgs := os.Args
	origFlags := flag.CommandLine
	origStdout := os.Stdout
	t.Cleanup(func() {
		os.Args = origArgs
		flag.CommandLine = origFlags
		os.Stdout = origStdout
	})

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := r.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	os.Stdout = w
	os.Args = append([]string{"numen-cards"}, args...)
	flag.CommandLine = flag.NewFlagSet("numen-cards", flag.ContinueOnError)
	flag.CommandLine.SetOutput(complaints)

	main()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func openReadOnly(t *testing.T) (*os.File, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return os.Open(path)
}

func TestMainVersion(t *testing.T) {
	if args, isChild := os.LookupEnv(argsOfMain); isChild {
		os.Args = append([]string{"numen-cards"}, strings.Fields(args)...)
		flag.CommandLine = flag.NewFlagSet("numen-cards", flag.ExitOnError)
		main()
		os.Exit(0)
	}

	if out := runMain(t, io.Discard, "-version"); !strings.HasPrefix(out, "numen-cards ") {
		t.Errorf("stdout = %q, want prefix %q", out, "numen-cards ")
	}

	t.Run("a version that cannot be written ends the command with a fault", func(t *testing.T) {
		readOnly, err := openReadOnly(t)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if closeErr := readOnly.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		})
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		command := exec.CommandContext(t.Context(), self, "-test.run=^TestMainVersion$")
		command.Env = append(os.Environ(), argsOfMain+"=-version")
		command.Stdout = readOnly
		command.Stderr = &stderr

		err = command.Run()

		var exited *exec.ExitError
		if !errors.As(err, &exited) || exited.ExitCode() != 1 {
			t.Fatalf("the command ended with %v, want exit status 1; it wrote %q", err, stderr.String())
		}
		if !strings.HasPrefix(stderr.String(), "numen-cards: ") {
			t.Errorf("stderr = %q, want the fault after %q", stderr.String(), "numen-cards: ")
		}
	})
}

// The index and the vault list a person names on the command line are read.
func TestMainReadsEveryFlagOfALaunch(t *testing.T) {
	dir := t.TempDir()
	given := map[string]string{
		"index":    filepath.Join(dir, "index.db"),
		"registry": filepath.Join(dir, "vaults.json"),
	}
	var complaints bytes.Buffer

	runMain(t, &complaints, "-version", "-index="+given["index"], "-registry="+given["registry"])

	if complaints.Len() != 0 {
		t.Fatalf("the flags were refused: %s", complaints.String())
	}
	for name, want := range given {
		if read := flag.CommandLine.Lookup(name); read == nil || read.Value.String() != want {
			t.Errorf("-%s was read as %v, want %q", name, read, want)
		}
	}
}

func TestMakeServices_IgnoresWriteFailure(t *testing.T) {
	services := makeServices("", failingWriter{})
	services.Resources.ErrorHandler(errors.New("ignored"))
}

func TestMakeServicesWritesPluginHostLogNextToIndexPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("AppData", filepath.Join(home, "appdata"))
	t.Setenv("LocalAppData", filepath.Join(home, "localappdata"))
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
	_ = makeServices(filepath.Join(customDir, "index.db"), io.Discard)

	customLogs, err := filepath.Glob(filepath.Join(customDir, "logs", "numen-*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(customLogs) != 1 {
		t.Fatalf("custom log files = %v, want 1 in %s", customLogs, filepath.Join(customDir, "logs"))
	}
}

func TestNotifyUser(t *testing.T) {
	origStderr := os.Stderr
	t.Cleanup(func() {
		os.Stderr = origStderr
	})

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := r.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	os.Stderr = w
	notifyUser("plugin ready")

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "plugin ready\n"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

func TestRun_InvalidSettings(t *testing.T) {
	dir := t.TempDir()
	badSettings := filepath.Join(dir, "numen.json")
	if err := os.WriteFile(badSettings, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(dir, "index.db"),
			RegistryPath: filepath.Join(dir, "vaults.json"),
			SettingsPath: badSettings,
		},
	}
	services := makeServices(cfg.IndexPath, io.Discard)
	if _, ok := errors.AsType[*json.SyntaxError](run(cfg, services, debugOptions{})); !ok {
		t.Fatal("run() with invalid settings did not refuse the settings file")
	}
}

// A start that stops at an index path that is a folder has already bounded its memory by the compute settings and
// logged the crash report it could not read.
func TestRun_OpenShellFailure(t *testing.T) {
	limit := debug.SetMemoryLimit(math.MaxInt64)
	t.Cleanup(func() { debug.SetMemoryLimit(limit) })
	t.Setenv("GOMEMLIMIT", "")
	dir := t.TempDir()
	cfg := container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(dir, "index.db"),
			RegistryPath: filepath.Join(dir, "vaults.json"),
			SettingsPath: filepath.Join(dir, "numen.json"),
		},
	}
	for _, folder := range []string{cfg.IndexPath, filepath.Join(dir, "logs", "crash.txt")} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	execution, preferences, endpoints := container.PreparePluginHost(nil, nil, nil, false)
	services := platform.Installation{
		Execution:   execution,
		Preferences: preferences,
		Endpoints:   endpoints,
		Resources:   container.NewResources(),
	}

	err := run(cfg, services, debugOptions{})

	if failure, ok := index.GetOpenFailure(cfg.IndexPath, err); !ok || failure != index.PathIsFolder {
		t.Fatalf("run() with a folder as index path = %v, want the index refused as a folder", err)
	}
	if got := debug.SetMemoryLimit(-1); got == math.MaxInt64 {
		t.Error("the start set no memory limit")
	}
	logged, readErr := os.ReadFile(findLogFile(t, filepath.Join(dir, "logs")))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !strings.Contains(string(logged), "report crash") {
		t.Errorf("the crash report that could not be read is not in the log: %s", logged)
	}
}

func findLogFile(t *testing.T, dir string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "numen-*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("log files in %s = %v, %v; want one", dir, files, err)
	}
	return files[0]
}

func TestMakeApplication(t *testing.T) {
	shown := makeApplication(http.NotFoundHandler(), shutdown.NewSequence())
	if shown == nil {
		t.Fatal("makeApplication() returned nil")
	}
	menu := shown.Menu.GetApplicationMenu()
	if menu == nil {
		t.Fatal("application menu was not installed")
	}
	if runtime.GOOS == "darwin" {
		if menu.FindByRole(application.Quit) == nil || menu.FindByRole(application.Copy) == nil {
			t.Error("macOS application menu lacks Quit or Copy")
		}
	}
}
