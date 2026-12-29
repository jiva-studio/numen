// Package texts holds the sentences of the problems and the warnings of a search query: a window translates the keys the core sends
// with these files, and the terminal and the tools of agents write the English sentences.
package texts

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed locales/en.json
var englishFile []byte

// GetSearchProblemText returns the English sentence of a problem or a warning of a search query. A message that is
// not a key is returned as it is.
func GetSearchProblemText(message string, params map[string]string) string {
	var english map[string]string
	if err := json.Unmarshal(englishFile, &english); err != nil {
		return message
	}
	if sentence, isKey := FindSentence(english, message, params); isKey {
		return sentence
	}
	return message
}

// FindSentence replaces only plain {name} parameters: a plural, a select or a date stays as it is written in the
// file.
func FindSentence(sentences map[string]string, key string, params map[string]string) (string, bool) {
	sentence, isKey := sentences[key]
	replacements := make([]string, 0, 2*len(params))
	for name, value := range params {
		replacements = append(replacements, "{"+name+"}", value)
	}
	return strings.NewReplacer(replacements...).Replace(sentence), isKey
}
