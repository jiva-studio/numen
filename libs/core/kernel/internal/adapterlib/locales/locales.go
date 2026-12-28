// Package locales holds the texts the core shows a person: the windows translate the keys it sends with these
// files, and the terminal and the log write the English sentences.
package locales

import (
	_ "embed"
	"encoding/json"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

//go:embed en.json
var englishFile string

// GetEnglishText returns the English sentence of a key of the core. A text that is not a key is returned as it is.
func GetEnglishText(text string, params map[string]string) string {
	var texts manifest.EnglishTexts
	if err := json.Unmarshal([]byte(englishFile), &texts); err != nil {
		return text
	}
	if sentence, isKey := texts.FindSentence(text, params); isKey {
		return sentence
	}
	return text
}
