// Package texts holds the sentences of the problems of a search query: a window translates the keys the core sends
// with these files, and the terminal and the tools of agents write the English sentences.
package texts

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed locales/en.json
var englishFile string

// GetSearchProblemText returns the English sentence of a problem of a search query. A message that is not a key is
// returned as it is.
func GetSearchProblemText(message string, params map[string]string) string {
	if sentence, isKey := FindSentence(englishFile, message, params); isKey {
		return sentence
	}
	return message
}

// FindSentence replaces only plain {name} parameters: a plural, a select or a date stays as it is written in the
// file. A file that is not valid JSON has no key.
func FindSentence(file, key string, params map[string]string) (string, bool) {
	var sentences map[string]string
	if err := json.Unmarshal([]byte(file), &sentences); err != nil {
		return "", false
	}
	sentence, isKey := sentences[key]
	replacements := make([]string, 0, 2*len(params))
	for name, value := range params {
		replacements = append(replacements, "{"+name+"}", value)
	}
	return strings.NewReplacer(replacements...).Replace(sentence), isKey
}
