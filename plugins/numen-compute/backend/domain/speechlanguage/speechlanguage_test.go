package speechlanguage_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/speechlanguage"
)

func TestGetCodeReturnsTheCodeOfTheTagOrOfItsLanguage(t *testing.T) {
	for tag, want := range map[string]string{"ru": "ru", "pt-BR": "pt-BR", "ru-RU": "ru", "sr-Latn-RS": "sr"} {
		if got, err := speechlanguage.GetCode(tag); got != want || err != nil {
			t.Errorf("GetCode(%q) = %q, %v, want %q", tag, got, err, want)
		}
	}
}

func TestGetCodeOfALanguageDeepgramDoesNotHaveIsErrUnsupported(t *testing.T) {
	for _, tag := range []string{"tt", "tt-RU", "multi", ""} {
		if got, err := speechlanguage.GetCode(tag); got != "" || !errors.Is(err, speechlanguage.ErrUnsupported) {
			t.Errorf("GetCode(%q) = %q, %v, want ErrUnsupported", tag, got, err)
		}
	}
}
