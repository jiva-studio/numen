package security

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

var (
	ErrProhibitedTempDir = errors.New("executing plugin binaries from temporary directory is prohibited")
	errEntrypointEscape  = errors.New("plugin entrypoint escapes plugin directory")
	ErrEmptyEntrypoint   = errors.New("plugin entrypoint is empty")
)

// IsSystemTempDir reports whether the given path resides within an operating system temporary directory.
func IsSystemTempDir(path string) bool {
	clean, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return false
	}
	eval, err := filepath.EvalSymlinks(clean)
	if err != nil {
		eval = ""
	}

	for _, tempDir := range getSystemTempDirs() {
		if pathscope.IsWithin(tempDir, clean) || (eval != "" && pathscope.IsWithin(tempDir, eval)) {
			return true
		}
	}
	return false
}

func getSystemTempDirs() []string {
	observed := make(map[string]struct{})
	var dirs []string
	record := func(p string) {
		if strings.TrimSpace(p) == "" {
			return
		}
		clean, err := filepath.Abs(filepath.Clean(p))
		if err == nil {
			if _, ok := observed[clean]; !ok {
				observed[clean] = struct{}{}
				dirs = append(dirs, clean)
			}
		}
		if eval, err := filepath.EvalSymlinks(clean); err == nil {
			if _, ok := observed[eval]; !ok {
				observed[eval] = struct{}{}
				dirs = append(dirs, eval)
			}
		}
	}

	record(os.TempDir())
	record(os.Getenv("TEMP"))
	record(os.Getenv("TMP"))
	if runtime.GOOS != "windows" {
		record("/tmp")
		record("/var/tmp")
	}
	return dirs
}

// IsProhibitedDir reports whether a plugin may not run from path: it lies in a
// temporary directory and not on the mount of the AppImage the application runs from.
func IsProhibitedDir(path string) bool {
	return isProhibited(path, readImageMount(selfExecutable, selfMountInfo))
}

func isProhibited(path string, image imageMount) bool {
	return IsSystemTempDir(path) && !image.contains(path)
}

// ValidateExecutablePath ensures an entrypoint stays within the plugin directory
// and outside temporary locations other than the mount of the running AppImage.
func ValidateExecutablePath(pluginDir, entrypoint string) (string, error) {
	return validateExecutablePath(pluginDir, entrypoint, readImageMount(selfExecutable, selfMountInfo))
}

func validateExecutablePath(pluginDir, entrypoint string, image imageMount) (string, error) {
	if strings.TrimSpace(entrypoint) == "" {
		return "", ErrEmptyEntrypoint
	}

	cleanDir, err := filepath.Abs(filepath.Clean(pluginDir))
	if err != nil {
		return "", fmt.Errorf("resolve plugin directory: %w", err)
	}

	binPath := filepath.Join(cleanDir, entrypoint)
	cleanBin, err := filepath.Abs(filepath.Clean(binPath))
	if err != nil {
		return "", fmt.Errorf("resolve binary path: %w", err)
	}

	if !pathscope.IsWithin(cleanDir, cleanBin) {
		return "", errEntrypointEscape
	}

	if isProhibited(cleanBin, image) || isProhibited(cleanDir, image) {
		return "", ErrProhibitedTempDir
	}

	realDir := cleanDir
	if evalDir, err := filepath.EvalSymlinks(cleanDir); err == nil {
		realDir = evalDir
	}

	return validateExecutableSymlink(realDir, cleanBin, image)
}

func validateExecutableSymlink(realDir, cleanBin string, image imageMount) (string, error) {
	realBin, err := filepath.EvalSymlinks(cleanBin)
	if err == nil {
		if isProhibited(realBin, image) {
			return "", ErrProhibitedTempDir
		}
		if !pathscope.IsWithin(realDir, realBin) {
			return "", errEntrypointEscape
		}
		return realBin, nil
	}

	fi, lerr := os.Lstat(cleanBin)
	if lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
		return validateBrokenExecutableSymlink(realDir, cleanBin, err)
	}

	return cleanBin, nil
}

func validateBrokenExecutableSymlink(realDir, cleanBin string, evalErr error) (string, error) {
	target, rerr := os.Readlink(cleanBin)
	if rerr != nil {
		return "", fmt.Errorf("resolve entrypoint symlink: %w", evalErr)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(cleanBin), target)
	}
	cleanTarget, absErr := filepath.Abs(filepath.Clean(target))
	if absErr != nil {
		return "", fmt.Errorf("resolve entrypoint symlink target: %w", absErr)
	}
	if IsSystemTempDir(cleanTarget) {
		return "", ErrProhibitedTempDir
	}
	if !pathscope.IsWithin(realDir, cleanTarget) {
		return "", errEntrypointEscape
	}
	return "", fmt.Errorf("resolve entrypoint symlink: %w", evalErr)
}
