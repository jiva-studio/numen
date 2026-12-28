package manifestjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"
)

var errNotUTF8 = errors.New("the file is not UTF-8")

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
		if !utf8.Valid(content) {
			return nil, fmt.Errorf("locale file %s: %w", name, errNotUTF8)
		}
		var texts map[string]string
		if err := json.Unmarshal(content, &texts); err != nil {
			return nil, fmt.Errorf("locale file %s: %w", name, err)
		}
		locales[strings.TrimSuffix(path.Base(name), ".json")] = string(content)
	}
	return locales, nil
}
