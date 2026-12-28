package language_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	enginesspeech "github.com/jiva-studio/numen/plugins/engines-speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
)

func TestFindReturnsTheModelAndItsCodeForTheTag(t *testing.T) {
	for tag, want := range map[string]language.Language{
		"ru":         {Tag: "ru", Model: "en-ru-uk.tzf", Code: "ru"},
		"ru-RU":      {Tag: "ru", Model: "en-ru-uk.tzf", Code: "ru"},
		"EN-us":      {Tag: "en", Model: "en-ru-uk.tzf", Code: "en"},
		"pt-BR":      {Tag: "pt", Model: "en-es-it-pt.tzf", Code: "pt"},
		"sr-Latn-RS": {Tag: "sr-Latn", Model: "bg-sr-hr-bs-sl-mk.tzf", Code: "sr_latn"},
		"sr-Cyrl":    {Tag: "sr", Model: "bg-sr-hr-bs-sl-mk.tzf", Code: "sr"},
		"no":         {Tag: "no", Model: "nl-sv-no-da-is-af.tzf", Code: "no-Bokmål"},
		"zh-TW":      {Tag: "zh-TW", Model: "zh.tzf", Code: "zh-Hant"},
		"zh-CN":      {Tag: "zh", Model: "zh.tzf", Code: "zh-Hans"},
		"zh-HK":      {Tag: "zh-HK", Model: "yue.tzf", Code: "yue"},
		"ar-KW":      {Tag: "ar-KW", Model: "ar.tzf", Code: "ar-Gulf"},
	} {
		if got, err := language.Find(tag); got != want || err != nil {
			t.Errorf("Find(%q) = %v, %v, want %v", tag, got, err, want)
		}
	}
}

func TestFindOfALanguageWithNoModelIsErrUnsupported(t *testing.T) {
	for _, tag := range []string{"", "la", "auto", "-", "r"} {
		if got, err := language.Find(tag); !errors.Is(err, language.ErrUnsupported) {
			t.Errorf("Find(%q) = %v, %v, want ErrUnsupported", tag, got, err)
		}
	}
}

func TestTheManifestDeclaresTheLanguagesAndTheirModels(t *testing.T) {
	var declared struct {
		Contributes struct {
			ConnectionTypes []struct {
				Languages []string `json:"languages"`
			} `json:"connectionTypes"`
		} `json:"contributes"`
		Dependencies []struct {
			ID string `json:"id"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal(enginesspeech.Manifest, &declared); err != nil {
		t.Fatal(err)
	}
	models := map[string]bool{language.Detector: false}
	for _, one := range declared.Dependencies {
		models[one.ID] = true
	}
	var tags []string
	for _, one := range language.List() {
		tags = append(tags, one.Tag)
		if !models[one.Model] {
			t.Errorf("the manifest does not declare the model %s of %s", one.Model, one.Tag)
		}
	}
	slices.Sort(tags)
	if got := declared.Contributes.ConnectionTypes[0].Languages; !slices.Equal(got, tags) {
		t.Errorf("the manifest declares the languages %v, want %v", got, tags)
	}
	if !models[language.Detector] {
		t.Errorf("the manifest does not declare %s", language.Detector)
	}
}
