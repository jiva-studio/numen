package theme_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
)

func TestEachColorSchemeIsReadFromItsWord(t *testing.T) {
	for word, scheme := range map[string]theme.ColorScheme{"system": theme.System, "light": theme.Light, "dark": theme.Dark} {
		if got := theme.ParseColorScheme(word); got != scheme {
			t.Errorf("ParseColorScheme(%q) = %v, want %v", word, got, scheme)
		}
		if got := scheme.GetName(); got != word {
			t.Errorf("GetName of %v = %q, want %q", scheme, got, word)
		}
	}
}

func TestAnUnknownWordIsTheSchemeOfTheSystem(t *testing.T) {
	for _, word := range []string{"", "Dark", "sepia"} {
		if got := theme.ParseColorScheme(word); got != theme.System {
			t.Errorf("ParseColorScheme(%q) = %v, want the scheme of the system", word, got)
		}
	}
}
