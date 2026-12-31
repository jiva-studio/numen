// Package codexcli reaches the Codex CLI and its files on this machine: it finds the program, lists the
// models it offers, builds the command lines of a run and starts the program in a process group of its own.
package codexcli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func getCodexPlaces() []string {
	return []string{
		"~/.local/bin/codex",
		"~/.codex/bin/codex",
		"~/.npm-global/bin/codex",
		"~/.bun/bin/codex",
		"/opt/homebrew/bin/codex",
		"/usr/local/bin/codex",
		"~/.nix-profile/bin/codex",
		"/run/current-system/sw/bin/codex",
	}
}

// FindCodex returns the path of the Codex CLI, or the bare name where not found.
func FindCodex(customPath ...string) string {
	return findCodexIn(getCodexPlaces(), customPath...)
}

func findCodexIn(places []string, customPath ...string) string {
	if len(customPath) > 0 && isRunnable(customPath[0]) {
		return customPath[0]
	}
	if found, err := exec.LookPath("codex"); err == nil {
		return found
	}
	home, err := os.UserHomeDir()
	// gomutants:disable-next-line BRANCH_IF reason="UserHomeDir returns an empty directory on error"
	if err != nil {
		// gomutants:disable-next-line STATEMENT_REMOVE reason="UserHomeDir returns an empty directory on error"
		home = ""
	}
	for _, p := range places {
		resolved := p
		if rest, ok := strings.CutPrefix(p, "~/"); ok && home != "" {
			resolved = filepath.Join(home, rest)
		}
		if isRunnable(resolved) {
			return resolved
		}
	}
	return "codex"
}

// Installation checks for the Codex CLI on this machine.
type Installation struct{}

// Find returns the program: the custom path when it is runnable, else the Codex found on this machine,
// else none.
func (Installation) Find(customPath string) string {
	found := FindCodex(customPath)
	if !isRunnable(found) {
		return ""
	}
	return found
}

func isRunnable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return slices.Contains([]string{".exe", ".cmd", ".bat"}, strings.ToLower(filepath.Ext(path)))
	}
	return info.Mode()&0o111 != 0
}
