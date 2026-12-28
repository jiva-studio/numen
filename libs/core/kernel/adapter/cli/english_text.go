package cli

import (
	"encoding/json"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
)

// getEnglishText returns the English sentence for text that is a key of the plugin's en.json, with {name} replaced
// by the param of that name, and any other text unchanged.
func getEnglishText(list plugincommand.List, pluginID, text string, params map[string]string) string {
	var english map[string]string
	if err := json.Unmarshal([]byte(list.GetLocales(pluginID)["en"]), &english); err != nil {
		return text
	}
	sentence, isKey := english[text]
	if !isKey {
		return text
	}
	replacements := make([]string, 0, 2*len(params))
	for name, value := range params {
		replacements = append(replacements, "{"+name+"}", value)
	}
	return strings.NewReplacer(replacements...).Replace(sentence)
}
