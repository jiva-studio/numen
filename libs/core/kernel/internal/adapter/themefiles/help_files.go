package themefiles

import (
	"io/fs"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

// ReadHelpFile returns the text of a help file of the plugin, from its folder or, for a plugin linked into
// the binary, which has none, from the files it was linked in with.
func (l *LinkedFiles) ReadHelpFile(installed manifest.DiscoveredPlugin, file string) (string, error) {
	if installed.Dir != "" {
		return manifestjson.ReadHelpFile(installed.Dir, file)
	}
	files, isLinked := l.GetPluginFiles(installed.Manifest.ID)
	if !isLinked {
		return "", fs.ErrNotExist
	}
	return manifestjson.ReadBuiltInHelpFile(files, file)
}
