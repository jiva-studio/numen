package speechlanguage_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	numencompute "github.com/jiva-studio/numen/plugins/numen-compute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/speechlanguage"
)

func TestGetCodeReturnsTheCodeOfTheTagOrOfItsLanguage(t *testing.T) {
	for tag, want := range map[string]string{
		"ru": "ru", "pt-BR": "pt-BR", "ru-RU": "ru", "sr-Latn-RS": "sr",
		"nb": "no", "nb-NO": "no", "nn": "no", "zh-Hant": "zh-TW", "zh-Hant-TW": "zh-TW", "zh-Hans": "zh", "yue": "zh-HK", "yue-HK": "zh-HK",
	} {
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

func TestTheManifestDeclaresTheLanguagesTheServerRecognizes(t *testing.T) {
	var declared struct {
		Contributes struct {
			ConnectionTypes []struct {
				Languages []string `json:"languages"`
			} `json:"connectionTypes"`
		} `json:"contributes"`
	}
	if err := json.Unmarshal(numencompute.Manifest, &declared); err != nil {
		t.Fatal(err)
	}
	if got := declared.Contributes.ConnectionTypes[0].Languages; !slices.Equal(got, speechlanguage.ListCodes()) {
		t.Errorf("the manifest declares %v, want %v", got, speechlanguage.ListCodes())
	}
}
