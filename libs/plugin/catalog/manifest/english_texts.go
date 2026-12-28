package manifest

// EnglishTexts holds the English sentences by key, as the file en.json of a plugin or of the core gives them.
type EnglishTexts map[string]string

// GetText returns the English sentence of a key. A text that is not a key is returned as it is.
func (t EnglishTexts) GetText(text string) string {
	if sentence, isKey := t[text]; isKey {
		return sentence
	}
	return text
}
