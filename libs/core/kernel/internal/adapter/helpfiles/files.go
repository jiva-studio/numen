// Package helpfiles reads the help files of the installed plugins.
package helpfiles

import (
	"io/fs"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

type linkedFiles interface {
	GetPluginFiles(pluginID string) (fs.FS, bool)
}

// Files reads the help of a plugin from its folder and, for a plugin linked into the binary, which has
// none, from the files it was linked in with.
type Files struct {
	linked linkedFiles
}

// New reads the files of the plugins linked into the binary from linked.
func New(linked linkedFiles) Files {
	return Files{linked: linked}
}

// ReadHelpFile returns the text of a help file of the plugin, under the rules of manifestjson.ReadHelpFile.
func (f Files) ReadHelpFile(installed manifest.DiscoveredPlugin, file string) (string, error) {
	if installed.Dir != "" {
		return manifestjson.ReadHelpFile(installed.Dir, file)
	}
	files, isLinked := f.linked.GetPluginFiles(installed.Manifest.ID)
	if !isLinked {
		return "", fs.ErrNotExist
	}
	return manifestjson.ReadBuiltInHelpFile(files, file)
}
