//go:build !windows && !darwin

package devicelanguage_test

import (
	"testing"

	"github.com/jiva-studio/numen/apps/desktop/shell/devicelanguage"
)

func TestTheLanguageIsTheOneOfTheMessagesOfTheSystem(t *testing.T) {
	cases := map[string]struct{ all, messages, lang, want string }{
		"the locale of the system":      {lang: "ru_RU.UTF-8", want: "ru-RU"},
		"a locale with a modifier":      {lang: "sr_RS@latin", want: "sr-RS"},
		"messages in another language":  {messages: "de_DE.UTF-8", lang: "en_US.UTF-8", want: "de-DE"},
		"one locale for every category": {all: "fr_FR", messages: "de_DE", lang: "en_US", want: "fr-FR"},
		"a system that names no locale": {},
	}
	for name, one := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("LC_ALL", one.all)
			t.Setenv("LC_MESSAGES", one.messages)
			t.Setenv("LANG", one.lang)

			if got := devicelanguage.GetTag(); got != one.want {
				t.Errorf("the language is %q, want %q", got, one.want)
			}
		})
	}
}
