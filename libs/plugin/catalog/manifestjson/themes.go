package manifestjson

import (
	"io/fs"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// ReadThemeFile returns the stylesheet of a theme declared by the plugin in dir. The file is
// resolved through symbolic links and must be a regular file inside the folder, of at most
// manifest.MaxThemeSize bytes.
func ReadThemeFile(dir, file string) (string, error) {
	if err := manifest.CheckThemeFile(file); err != nil {
		return "", err
	}
	return readFolderFile(dir, file, manifest.MaxThemeSize)
}

// ReadBuiltInThemeFile returns the stylesheet of a theme declared by a plugin linked into the binary, from files, the
// files of the plugin rooted at its folder. The file must be a regular file of at most manifest.MaxThemeSize bytes.
func ReadBuiltInThemeFile(files fs.FS, file string) (string, error) {
	if err := manifest.CheckThemeFile(file); err != nil {
		return "", err
	}
	return readBuiltInFile(files, file, manifest.MaxThemeSize)
}
