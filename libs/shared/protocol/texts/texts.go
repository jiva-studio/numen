// Package texts holds the sentences of the problems of a search query: a window translates the keys the core sends
// with these files, and the terminal and the tools of agents write the English sentences.
package texts

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed locales/en.json
var englishFile []byte

// GetSearchProblemText returns the English sentence of a problem of a search query. A message that is not a key is
// returned as it is.
func GetSearchProblemText(message string, params map[string]string) string {
	var sentences map[string]string
	if err := json.Unmarshal(englishFile, &sentences); err != nil {
		return message
	}
	sentence, isKey := sentences[message]
	if !isKey {
		return message
	}
	replacements := make([]string, 0, 2*len(params))
	for name, value := range params {
		replacements = append(replacements, "{"+name+"}", value)
	}
	return strings.NewReplacer(replacements...).Replace(sentence)
}
