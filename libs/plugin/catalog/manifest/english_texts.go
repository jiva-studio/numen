package manifest

import "strings"

// EnglishTexts holds the English sentences by key, as the file en.json of a plugin or of the core gives them.
type EnglishTexts map[string]string

// GetText returns the English sentence of a key. A text that is not a key is returned as it is.
func (t EnglishTexts) GetText(text string) string {
	if sentence, isKey := t.FindSentence(text, nil); isKey {
		return sentence
	}
	return text
}

// FindSentence replaces only plain {name} parameters: a plural, a select or a date stays as it is written in the
// file.
func (t EnglishTexts) FindSentence(key string, params map[string]string) (string, bool) {
	sentence, isKey := t[key]
	replacements := make([]string, 0, 2*len(params))
	for name, value := range params {
		replacements = append(replacements, "{"+name+"}", value)
	}
	return strings.NewReplacer(replacements...).Replace(sentence), isKey
}
