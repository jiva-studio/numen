package manifestjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const englishLanguage = "en"

var errNotUTF8 = errors.New("the file is not UTF-8")

// readLocales returns the content of each locale file by its language, and the texts of the English one.
func readLocales(files fs.FS) (map[string]string, manifest.EnglishTexts, error) {
	names, err := fs.Glob(files, "locales/*.json")
	if err != nil {
		return nil, nil, err
	}
	locales := make(map[string]string, len(names))
	var english manifest.EnglishTexts
	for _, name := range names {
		content, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, nil, err
		}
		if !utf8.Valid(content) {
			return nil, nil, fmt.Errorf("locale file %s: %w", name, errNotUTF8)
		}
		var texts map[string]string
		if err := json.Unmarshal(content, &texts); err != nil {
			return nil, nil, fmt.Errorf("locale file %s: %w", name, err)
		}
		language := strings.TrimSuffix(path.Base(name), ".json")
		locales[language] = string(content)
		if language == englishLanguage {
			english = texts
		}
	}
	return locales, english, nil
}
