package cli

import (
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/locales"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
)

func getEnglishText(list plugincommand.List, pluginID, text string, params map[string]string) string {
	if sentence, isKey := locales.FindSentence(list.GetLocales(pluginID)["en"], text, params); isKey {
		return sentence
	}
	return locales.GetEnglishText(text, params)
}
