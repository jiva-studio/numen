package security

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestValidateExecutablePath(t *testing.T) {
	t.Run("valid binary inside regular directory", func(t *testing.T) {
		pluginDir, err := filepath.Abs(filepath.Join(string(filepath.Separator), "opt", "numen", "plugins", "ocr"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := ValidateExecutablePath(pluginDir, "bin/engines.ocr")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := filepath.Join(pluginDir, "bin", "engines.ocr")
		if got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("entrypoint escaping plugin directory rejected", func(t *testing.T) {
		pluginDir := filepath.Join(string(filepath.Separator), "opt", "numen", "plugins", "ocr")
		_, err := ValidateExecutablePath(pluginDir, "../../bin/escape")
		if !errors.Is(err, errEntrypointEscape) {
			t.Fatalf("expected errEntrypointEscape, got %v", err)
		}
	})

	t.Run("prohibits execution from system temp directory", func(t *testing.T) {
		tempDir := t.TempDir()
		_, err := ValidateExecutablePath(tempDir, "plugin.exe")
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected errProhibitedTempDir, got %v", err)
		}
	})

	t.Run("empty entrypoint rejected", func(t *testing.T) {
		_, err := ValidateExecutablePath("/opt/plugin", "")
		if !errors.Is(err, ErrEmptyEntrypoint) {
			t.Fatalf("expected errEmptyEntrypoint, got %v", err)
		}
	})

	t.Run("symlink escaping plugin directory rejected", func(t *testing.T) {
		pluginDir := createPluginTestDir(t, "plugin-test-*")
		outsideDir := createPluginTestDir(t, "outside-test-*")

		outsideBin := filepath.Join(outsideDir, "target.bin")
		if err := os.WriteFile(outsideBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		symlink := filepath.Join(pluginDir, "escape.bin")
		if err := os.Symlink(outsideBin, symlink); err != nil {
			t.Fatal(err)
		}

		_, err := ValidateExecutablePath(pluginDir, "escape.bin")
		if !errors.Is(err, errEntrypointEscape) {
			t.Fatalf("expected errEntrypointEscape, got %v", err)
		}
	})

	t.Run("symlink pointing into system temp directory rejected", func(t *testing.T) {
		pluginDir := createPluginTestDir(t, "plugin-test-*")

		tempFile := filepath.Join(t.TempDir(), "evil.bin")
		if err := os.WriteFile(tempFile, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		symlink := filepath.Join(pluginDir, "temp-link.bin")
		if err := os.Symlink(tempFile, symlink); err != nil {
			t.Fatal(err)
		}

		_, err := ValidateExecutablePath(pluginDir, "temp-link.bin")
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected errProhibitedTempDir, got %v", err)
		}
	})

	t.Run("symlink inside plugin directory accepted", func(t *testing.T) {
		pluginDir := createPluginTestDir(t, "plugin-test-*")

		realBin := filepath.Join(pluginDir, "actual.bin")
		if err := os.WriteFile(realBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		symlink := filepath.Join(pluginDir, "link.bin")
		if err := os.Symlink("actual.bin", symlink); err != nil {
			t.Fatal(err)
		}

		got, err := ValidateExecutablePath(pluginDir, "link.bin")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		realAbs, err := filepath.EvalSymlinks(realBin)
		if err != nil {
			t.Fatal(err)
		}
		if got != realAbs {
			t.Fatalf("got %s, want %s", got, realAbs)
		}
	})

	t.Run("exact parent entrypoint rejected", func(t *testing.T) {
		pluginDir := createPluginTestDir(t, "plugin-parent-*")
		_, err := ValidateExecutablePath(pluginDir, "..")
		if !errors.Is(err, errEntrypointEscape) {
			t.Fatalf("expected errEntrypointEscape, got %v", err)
		}
	})

	t.Run("symlinked plugin directory resolves real root", func(t *testing.T) {
		realPluginDir := createPluginTestDir(t, "plugin-real-*")
		linkBase := createPluginTestDir(t, "plugin-linkbase-*")
		linkDir := filepath.Join(linkBase, "plugin-alias")
		if err := os.Symlink(realPluginDir, linkDir); err != nil {
			t.Fatal(err)
		}
		realBin := filepath.Join(realPluginDir, "run.bin")
		if err := os.WriteFile(realBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		got, err := ValidateExecutablePath(linkDir, "run.bin")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want, err := filepath.EvalSymlinks(realBin)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("symlink pointing to plugin parent directory rejected", func(t *testing.T) {
		pluginDir := createPluginTestDir(t, "plugin-parent-link-*")
		symlink := filepath.Join(pluginDir, "up.bin")
		if err := os.Symlink(filepath.Dir(pluginDir), symlink); err != nil {
			t.Fatal(err)
		}
		_, err := ValidateExecutablePath(pluginDir, "up.bin")
		if !errors.Is(err, errEntrypointEscape) {
			t.Fatalf("expected errEntrypointEscape, got %v", err)
		}
	})

	t.Run("broken symlink to temp directory rejected", func(t *testing.T) {
		pluginDir := createPluginTestDir(t, "plugin-broken-tmp-*")
		symlink := filepath.Join(pluginDir, "broken-tmp.bin")
		if err := os.Symlink(filepath.Join(t.TempDir(), "missing.bin"), symlink); err != nil {
			t.Fatal(err)
		}
		_, err := ValidateExecutablePath(pluginDir, "broken-tmp.bin")
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected ErrProhibitedTempDir, got %v", err)
		}
	})

	t.Run("broken relative symlink escaping plugin directory rejected", func(t *testing.T) {
		pluginDir := createPluginTestDir(t, "plugin-broken-rel-*")
		symlink := filepath.Join(pluginDir, "broken-rel.bin")
		if err := os.Symlink(filepath.Join("..", "missing-outside.bin"), symlink); err != nil {
			t.Fatal(err)
		}
		_, err := ValidateExecutablePath(pluginDir, "broken-rel.bin")
		if !errors.Is(err, errEntrypointEscape) {
			t.Fatalf("expected errEntrypointEscape, got %v", err)
		}
	})

	t.Run("broken symlink targeting plugin parent directory rejected", func(t *testing.T) {
		pluginDir := createPluginTestDir(t, "plugin-broken-parent-*")
		symlink := filepath.Join(pluginDir, "broken-parent.bin")
		if err := os.Symlink("..", symlink); err != nil {
			t.Fatal(err)
		}
		// Ensure validateBrokenExecutableSymlink handles exact ".." relative target.
		realDir, err := filepath.EvalSymlinks(pluginDir)
		if err != nil {
			t.Fatal(err)
		}
		_, err = validateBrokenExecutableSymlink(realDir, symlink, os.ErrNotExist)
		if !errors.Is(err, errEntrypointEscape) {
			t.Fatalf("expected errEntrypointEscape, got %v", err)
		}
	})

	t.Run("broken symlink staying inside plugin directory wraps eval error", func(t *testing.T) {
		pluginDir := createPluginTestDir(t, "plugin-broken-in-*")
		symlink := filepath.Join(pluginDir, "broken-in.bin")
		if err := os.Symlink("missing-inside.bin", symlink); err != nil {
			t.Fatal(err)
		}
		_, err := ValidateExecutablePath(pluginDir, "broken-in.bin")
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected wrapped os.ErrNotExist, got %v", err)
		}
	})
}

func TestIsSystemTempDir(t *testing.T) {
	outsideDir := createPluginTestDir(t, "temp-check-out-*")
	tempDir := t.TempDir()

	if !IsSystemTempDir(tempDir) {
		t.Fatalf("expected %s to be recognized as temp dir", tempDir)
	}
	if IsSystemTempDir(outsideDir) {
		t.Fatalf("expected %s not to be a temp dir", outsideDir)
	}
	if IsSystemTempDir(filepath.Join(outsideDir, "missing-child")) {
		t.Fatalf("expected nonexistent path outside temp not to be a temp dir")
	}

	controlledTemp := filepath.Join(outsideDir, "controlled-temp")
	if err := os.MkdirAll(controlledTemp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEMP", controlledTemp)
	if !IsSystemTempDir(controlledTemp) {
		t.Fatalf("expected controlled temp %s to be recognized as temp dir", controlledTemp)
	}
	if IsSystemTempDir(outsideDir) {
		t.Fatalf("expected parent %s of controlled temp dir not to be a temp dir", outsideDir)
	}

	linkToTemp := filepath.Join(outsideDir, "to-temp")
	if err := os.Symlink(controlledTemp, linkToTemp); err != nil {
		t.Fatal(err)
	}
	if !IsSystemTempDir(linkToTemp) {
		t.Fatalf("expected symlink into temp dir to be detected")
	}

	linkToTempParent := filepath.Join(outsideDir, "to-temp-parent")
	if err := os.Symlink(outsideDir, linkToTempParent); err != nil {
		t.Fatal(err)
	}
	if IsSystemTempDir(linkToTempParent) {
		t.Fatalf("expected symlink to temp parent %s not to be a temp dir", outsideDir)
	}

	customTemp := createPluginTestDir(t, "custom-temp-*")
	customTmp := createPluginTestDir(t, "custom-tmp-*")
	t.Setenv("TEMP", customTemp)
	t.Setenv("TMP", customTmp)
	if !IsSystemTempDir(filepath.Join(customTemp, "a.bin")) {
		t.Fatalf("expected TEMP path to be detected")
	}
	if !IsSystemTempDir(filepath.Join(customTmp, "b.bin")) {
		t.Fatalf("expected TMP path to be detected")
	}

	if runtime.GOOS != "windows" {
		customTmpDir := createPluginTestDir(t, "custom-tmpdir-*")
		t.Setenv("TMPDIR", customTmpDir)
		if !IsSystemTempDir(filepath.Join(customTmpDir, "c.bin")) {
			t.Fatalf("expected TMPDIR path to be detected")
		}
		if !IsSystemTempDir("/tmp/plugin.bin") {
			t.Fatalf("expected /tmp path to be detected")
		}
		if !IsSystemTempDir("/var/tmp/plugin.bin") {
			t.Fatalf("expected /var/tmp path to be detected")
		}
	}
}

func TestGetSystemTempDirsDeduplicatesAndResolvesSymlinks(t *testing.T) {
	realDir := createPluginTestDir(t, "temp-real-*")
	linkBase := createPluginTestDir(t, "temp-linkbase-*")
	linkDir := filepath.Join(linkBase, "alias")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}

	t.Setenv("TEMP", linkDir)
	t.Setenv("TMP", linkDir)

	dirs := getSystemTempDirs()
	realEval, err := filepath.EvalSymlinks(realDir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(dirs, linkDir) {
		t.Fatalf("expected %s in %v", linkDir, dirs)
	}
	if !slices.Contains(dirs, realEval) {
		t.Fatalf("expected resolved %s in %v", realEval, dirs)
	}

	seen := make(map[string]struct{}, len(dirs))
	for _, d := range dirs {
		if _, dup := seen[d]; dup {
			t.Fatalf("duplicate temp dir %s in %v", d, dirs)
		}
		seen[d] = struct{}{}
	}
}

func createPluginTestDir(t *testing.T, pattern string) string {
	t.Helper()
	name := strings.ReplaceAll(pattern, "*", rand.Text())
	if err := os.Mkdir(name, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(name); err != nil {
			t.Error(err)
		}
	})
	abs, err := filepath.Abs(name)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}
