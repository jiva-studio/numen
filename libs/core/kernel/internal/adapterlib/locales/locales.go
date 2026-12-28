// Package locales holds the texts the core shows a person: the windows translate the keys it sends with these
// files, and the terminal and the log write the English sentences.
package locales

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed en.json
var englishFile string

// GetEnglishText returns the English sentence of a key of the core. A text that is not a key is returned as it is.
func GetEnglishText(text string, params map[string]string) string {
	if sentence, isKey := FindSentence(englishFile, text, params); isKey {
		return sentence
	}
	return text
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
