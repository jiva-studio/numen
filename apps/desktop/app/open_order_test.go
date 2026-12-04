package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const earlierCrash = "panic: assignment to entry in nil map\n\ngoroutine 42 [running]:\nmain.indexVault()\n"

func readLogLines(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil || len(files) == 0 {
		t.Fatalf("log files in %s: %v, %v", dir, files, err)
	}
	slices.Sort(files)
	var lines []string
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, strings.Split(strings.TrimSpace(string(text)), "\n")...)
	}
	return lines
}

func findLogLine(lines []string, text string) int {
	return slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, text) })
}

// The crash an earlier run left behind is written into the log before the window opens its vault, and the
// vault is closed only once every pass behind it has stopped.
func TestTheCrashOfAnEarlierRunIsLoggedBeforeTheVaultOpens(t *testing.T) {
	cfg := newWindowConfig(t)
	services := makeTestServices()
	if _, err := cfg.EnsureVault(services.Resources, t.TempDir(), "one", false); err != nil {
		t.Fatal(err)
	}
	logs := filepath.Join(filepath.Dir(cfg.IndexPath), "logs")
	if err := os.MkdirAll(logs, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logs, "crash.txt"), []byte(earlierCrash), 0o600); err != nil {
		t.Fatal(err)
	}

	displayed, err := openInstallation(t.Context(), cfg, services, "one", &windowFrame{})
	if err != nil {
		t.Fatal(err)
	}
	if err := displayed.opened.Close(); err != nil {
		t.Fatal(err)
	}

	lines := readLogLines(t, logs)
	crashed := findLogLine(lines, "Numen crashed in an earlier run")
	opened := findLogLine(lines, `"Vault opened"`)
	closed := findLogLine(lines, `"Vault closed"`)
	if crashed < 0 || opened < crashed || closed < opened {
		t.Errorf("the crash is line %d, the vault opened at %d and closed at %d of %q", crashed, opened, closed, lines)
	}
}
