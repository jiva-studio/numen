package manifestjson

import (
	"bytes"
	"fmt"
	"io/fs"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// ReadLinkedPlugin reads a plugin linked into a binary from its manifest.json and the files it carries, nil for none.
func ReadLinkedPlugin(manifestJSON []byte, files fs.FS) (manifest.DiscoveredPlugin, error) {
	parsed, err := Read(bytes.NewReader(manifestJSON))
	if err != nil {
		return manifest.DiscoveredPlugin{}, err
	}
	var locales map[string]string
	var english manifest.EnglishTexts
	if files != nil {
		if locales, english, err = readLocales(files); err != nil {
			return manifest.DiscoveredPlugin{}, fmt.Errorf("read locales of %s: %w", parsed.ID, err)
		}
	}
	return manifest.DiscoveredPlugin{Dir: "", Manifest: parsed, Locales: locales, EnglishTexts: english}, nil
}
