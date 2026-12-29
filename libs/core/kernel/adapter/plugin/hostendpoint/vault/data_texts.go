package vault

import (
	"encoding/json"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultdata"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/locales"
)

func getEntryTexts(entry vaultdata.Entry, key string) map[string]string {
	files := entry.Locales
	if entry.Owner == "" {
		files = locales.GetFiles()
	}
	texts := map[string]string{"en": key}
	for language, file := range files {
		var sentences map[string]string
		if err := json.Unmarshal([]byte(file), &sentences); err != nil {
			continue
		}
		if sentence, isKnown := sentences[key]; isKnown {
			texts[language] = sentence
		}
	}
	return texts
}
