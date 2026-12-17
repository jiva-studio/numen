package searchsource

import "slices"

// NoSource is the value of the setting search.source that chooses no source: search is full-text only.
const NoSource = "none"

// Choice is the plugin opened as the search source, empty where none is, and Unchosen, the plugins that offer a
// source while the setting is unset and more than one does: the person has to choose one of them.
type Choice struct {
	PluginID string
	Unchosen []string
}

// Choose returns the source the value of the setting search.source chooses among offered, the enabled plugins that
// declare search.source. A plugin id chooses that plugin where offered holds it and no source otherwise, and NoSource
// chooses none. An unset value chooses the one plugin offered, and none where none or several are offered.
func Choose(setting string, offered []string) Choice {
	switch {
	case setting == NoSource:
		return Choice{}
	case setting != "":
		if slices.Contains(offered, setting) {
			return Choice{PluginID: setting}
		}
		return Choice{}
	case len(offered) == 1:
		return Choice{PluginID: offered[0]}
	case len(offered) > 1:
		return Choice{Unchosen: slices.Clone(offered)}
	default:
		return Choice{}
	}
}
