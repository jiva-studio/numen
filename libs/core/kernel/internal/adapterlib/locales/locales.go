// Package locales holds the texts the core shows a person: the windows translate the keys it sends with these
// files, and the terminal and the log write the English sentences.
package locales

import (
	"embed"
	"encoding/json"
	"io/fs"
	"path"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/protocol/texts"
)

//go:embed en.json
var englishFile string

//go:embed *.json
var files embed.FS

// GetFiles returns the content of each locale file of the core, by its language.
func GetFiles() map[string]string {
	names, err := fs.Glob(files, "*.json")
	if err != nil {
		return nil
	}
	content := make(map[string]string, len(names))
	for _, name := range names {
		file, err := fs.ReadFile(files, name)
		if err != nil {
			continue
		}
		content[strings.TrimSuffix(name, path.Ext(name))] = string(file)
	}
	return content
}

// GetEnglishText returns the English sentence of a key of the core. A text that is not a key is returned as it is.
func GetEnglishText(text string, params map[string]string) string {
	var english map[string]string
	if err := json.Unmarshal([]byte(englishFile), &english); err != nil {
		return text
	}
	if sentence, isKey := texts.FindSentence(english, text, params); isKey {
		return sentence
	}
	return text
}
