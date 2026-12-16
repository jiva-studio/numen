// Package settings reads and writes the installation's settings file.
//
// The file is JSON, in the desktop's configuration folder. Every user-changeable
// setting is a section of it, so all settings are in one file. It is named after
// the application, so its purpose is clear wherever it is displayed or copied.
// The list of vaults is not stored here: the application rewrites it when a vault
// is added, and a file the application rewrites is unsuitable for manually edited
// values.
//
// A missing file is an untouched installation. Every field the file omits keeps
// its default, so a file naming one setting is valid.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Document is the settings file as declared by the composition root: one object
// whose fields are the sections, in file order.
// An adapter's configuration is that adapter's section; the document decides its place.
// A document starts with the defaults of an unconfigured installation, so a
// file that omits or half-names a section loads complete.
type Document interface {
	// GetVersion is the shape the file was written at, GetAppearance how the
	// window is drawn. Each is read and put right as the file is read.
	GetVersion() *int
	GetAppearance() *Appearance

	// AddNotice records one line of text about the file's contents.
	AddNotice(reply string)
}

// Titles is whether a note's title and its filename are kept in sync.
type Titles struct {
	SyncTitleAndFilename *bool `json:"syncTitleAndFilename"`
}

// Sync is whether a note's title and its filename are kept as one name. A
// section naming nothing keeps them one name.
func (n Titles) Sync() bool {
	return n.SyncTitleAndFilename == nil || *n.SyncTitleAndFilename
}

// DefaultVersion is the shape a file this build writes is written at.
const DefaultVersion = 1

// DefaultAppearance, DefaultTitles and DefaultPerformance are the values of an unconfigured
// installation: the defaults the declaration of the shell gives.
func DefaultAppearance() Appearance {
	return Appearance{
		InterfaceScale: getAppNumber(keyInterfaceScale),
		TextScale:      getAppNumber(keyTextScale),
		Mode:           getAppString(keyMode),
		Theme:          getAppString(keyTheme),
		ScrollBars:     getAppString(keyScrollBars),
	}
}

func DefaultTitles() Titles {
	isOn := getAppBool(keySyncNaming)
	return Titles{SyncTitleAndFilename: &isOn}
}

func DefaultPerformance() Performance {
	return Performance{
		Profile:               getAppString(keyProfile),
		DisableDmabufRenderer: getAppBool(keyDisableDmabufRenderer),
	}
}

func DefaultCompute() Compute {
	return Compute{Device: getAppString(keyDevice)}
}

// GetPath is where the settings live.
func GetPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return GetPathIn(dir), nil
}

// GetPathIn is where the settings live under the user configuration folder dir.
func GetPathIn(dir string) string {
	return filepath.Join(dir, "numen", "numen.json")
}

// OpenAt reads the file into the document handed in. A file that is not there
// is an untouched installation, and is written down as what it is doing.
func (f *Files) OpenAt(path string, into Document) error {
	if f == nil {
		return ErrNoFiles
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if !errors.Is(f.createDefaults(path, into), errWrittenMeanwhile) {
			return nil
		}
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("%s: %s: %w", path, describeErrorLocation(err), err)
	}
	// Unmarshal accepts a bare null and leaves the defaults in place, so the bytes
	// are checked again to be a single object.
	if err := checkObject(raw); err != nil {
		return err
	}
	raiseVersion(into)
	return nil
}

var errWrittenMeanwhile = errors.New("the settings file was written by another process")

func (f *Files) createDefaults(path string, into Document) error {
	// An unconfigured installation is written with its effective values, including
	// the size the desktop requests. A machine that cannot write the file runs with
	// the same settings.
	appearance := into.GetAppearance()
	was := appearance.InterfaceScale
	appearance.InterfaceScale = getDesktopScale()
	err := f.writeAbsent(path, into)
	switch {
	case errors.Is(err, errWrittenMeanwhile):
		appearance.InterfaceScale = was
	case err != nil && !isUnwritable(err):
		warn(into, "%s: cannot write the file: %v; the default settings apply and are not saved", path, err)
	}
	return err
}

func (f *Files) writeAbsent(path string, target Document) error {
	raw, err := json.MarshalIndent(target, "", "  ")
	if err != nil {
		return err
	}
	_, err = f.run(path, func(path string) error {
		// Every writer holds the lock, so a file found under it was written by another
		// process that opened the installation at the same time.
		if _, err := os.Stat(path); err == nil {
			return errWrittenMeanwhile
		}
		return writeFileAtomically(path, append(raw, '\n'))
	})
	return err
}

func raiseVersion(into Document) {
	if version := into.GetVersion(); *version < DefaultVersion {
		*version = DefaultVersion
	}
}

func warn(into Document, response string, about ...any) {
	into.AddNotice(fmt.Sprintf(response, about...))
}

// GetAdjacentPath returns the path of name in the folder of the registry file, and false while no registry path is
// set.
func GetAdjacentPath(registryPath, name string) (string, bool) {
	if registryPath == "" {
		return "", false
	}
	return filepath.Join(filepath.Dir(registryPath), name), true
}

// LocateFile returns the settings file: settingsPath where one is set, else numen.json beside the registry,
// else the file in the platform's own location.
func LocateFile(settingsPath, registryPath string) (string, error) {
	if settingsPath != "" {
		return settingsPath, nil
	}
	if file, isAdjacent := GetAdjacentPath(registryPath, "numen.json"); isAdjacent {
		return file, nil
	}
	return GetPath()
}

// LocateThemes returns the folder of the user's themes: themesPath where one is set, else the themes folder
// beside the registry, and false where neither is set and the platform's own folder holds them.
func LocateThemes(themesPath, registryPath string) (string, bool) {
	if themesPath != "" {
		return themesPath, true
	}
	return GetAdjacentPath(registryPath, "themes")
}
