package manifestjson

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// DiscoveryProblem describes a plugin directory that could not be registered.
type DiscoveryProblem struct {
	Dir string
	Err error
}

func ReadFile(path string) (m manifest.Manifest, err error) {
	file, err := os.Open(path)
	if err != nil {
		return manifest.Manifest{}, err
	}
	// gomutants:disable-next-line STATEMENT_REMOVE reason="closing read-only file does not fail"
	defer func() { err = errors.Join(err, file.Close()) }()
	return Read(file)
}

// Discover scans directories and loads every valid plugin manifest found; the rest are reported as problems.
func Discover(dirs []string) ([]manifest.DiscoveredPlugin, []DiscoveryProblem) {
	observed := make(map[string]string)
	seenDirs := make(map[string]bool)
	var found []manifest.DiscoveredPlugin
	var problems []DiscoveryProblem

	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		cleanDir := getAbsolutePath(dir)
		if seenDirs[cleanDir] {
			continue
		}
		seenDirs[cleanDir] = true

		plugins, dirProblems := scanDirectory(cleanDir, observed)
		found = append(found, plugins...)
		problems = append(problems, dirProblems...)
	}
	return found, problems
}

func getAbsolutePath(path string) string {
	clean := filepath.Clean(path)
	if abs, err := filepath.Abs(clean); err == nil {
		return abs
	}
	return clean
}

func scanDirectory(dir string, visited map[string]string) ([]manifest.DiscoveredPlugin, []DiscoveryProblem) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		// Windows answers a read of a file as a folder with ERROR_PATH_NOT_FOUND, a not-exist error there.
		if _, statErr := os.Stat(dir); os.IsNotExist(statErr) {
			return nil, nil
		}
		return nil, []DiscoveryProblem{{Dir: dir, Err: fmt.Errorf("read plugin dir %s: %w", dir, err)}}
	}

	var found []manifest.DiscoveredPlugin
	var problems []DiscoveryProblem
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pluginDir := filepath.Join(dir, entry.Name())
		p, err := scanPluginDir(pluginDir, visited)
		if err != nil {
			problems = append(problems, DiscoveryProblem{Dir: pluginDir, Err: err})
			continue
		}
		if p.Dir != "" {
			found = append(found, p)
		}
	}
	return found, problems
}

func scanPluginDir(pluginDir string, seenCount map[string]string) (manifest.DiscoveredPlugin, error) {
	manifestPath := filepath.Join(pluginDir, manifest.FileName)
	m, err := ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return manifest.DiscoveredPlugin{}, nil
		}
		return manifest.DiscoveredPlugin{}, fmt.Errorf("read manifest %s: %w", manifestPath, err)
	}

	for _, theme := range m.Contributes.Themes {
		if _, err := ReadThemeFile(pluginDir, theme.File); err != nil {
			return manifest.DiscoveredPlugin{}, fmt.Errorf("theme %q of %s: %w", theme.ID, manifestPath, err)
		}
	}

	locales, english, err := readLocales(os.DirFS(pluginDir))
	if err != nil {
		return manifest.DiscoveredPlugin{}, fmt.Errorf("read locales of %s: %w", manifestPath, err)
	}

	cleanPluginDir := getAbsolutePath(pluginDir)
	if existingDir, ok := seenCount[m.ID]; ok {
		return manifest.DiscoveredPlugin{}, fmt.Errorf("duplicate plugin id %q in %s and %s", m.ID, existingDir, cleanPluginDir)
	}
	seenCount[m.ID] = cleanPluginDir
	return manifest.DiscoveredPlugin{Dir: cleanPluginDir, Manifest: m, Locales: locales, EnglishTexts: english}, nil
}
