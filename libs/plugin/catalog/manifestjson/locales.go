package manifestjson

import (
	"io/fs"
	"path"
	"strings"
)

// readLocales returns the content of each file of the locales folder in the files of a plugin, by its language. It is
// empty for a plugin without the folder.
func readLocales(files fs.FS) (map[string]string, error) {
	names, err := fs.Glob(files, "locales/*.json")
	if err != nil {
		return nil, err
	}
	locales := make(map[string]string, len(names))
	for _, name := range names {
		content, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		locales[strings.TrimSuffix(path.Base(name), ".json")] = string(content)
	}
	return locales, nil
}
