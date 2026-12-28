package plugincommand

import (
	"encoding/json"
	"strings"
)

// GetEnglishText returns the English sentence of the plugin of the id for text that is a key of its en.json, with
// {name} replaced by the param of that name, and any other text unchanged.
func (u List) GetEnglishText(pluginID, text string, params map[string]string) string {
	var english map[string]string
	if err := json.Unmarshal([]byte(u.commands.GetParts(pluginID).Locales["en"]), &english); err != nil {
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
