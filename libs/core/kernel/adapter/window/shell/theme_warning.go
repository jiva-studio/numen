package shell

import "github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/locales"

// NewThemeWarning returns what gives notify each theme warning as an English sentence. An empty text, which
// withdraws a warning, gives nothing.
func NewThemeWarning(notify func(message string)) func(text string, params map[string]string) {
	return func(text string, params map[string]string) {
		if text != "" {
			notify("themes: " + locales.GetEnglishText(text, params))
		}
	}
}
