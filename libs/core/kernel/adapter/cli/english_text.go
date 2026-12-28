package cli

import (
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/locales"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/shared/protocol/texts"
)

func getEnglishText(list plugincommand.List, pluginID, text string, params map[string]string) string {
	if sentence, isKey := texts.FindSentence(list.GetLocales(pluginID)["en"], text, params); isKey {
		return sentence
	}
	return locales.GetEnglishText(text, params)
}
