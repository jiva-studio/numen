package settings_test

import (
	"strconv"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const languageKey = "speech.language"

func createLanguageWriter(file *memoryFile, languages ...string) *settings.WriteDeviceLanguage {
	options := make(manifest.SettingOptions, 0, len(languages))
	for _, one := range languages {
		options = append(options, manifest.SettingOption{Value: one})
	}
	declared := appDeclarations{{Key: languageKey, Type: "enum", Options: options}}
	check := settings.NewCheckSettings(jsonCodec{}, declare([]string{"app", languageKey}), nil, &pluginHost{})
	return settings.NewWriteDeviceLanguage(file.ReadUnchecked, declared, settings.NewWriteSettings(check, file, refreshRecorder{new([]string)}))
}

func TestTheFirstDictationLanguageIsTheDeclaredOneClosestToTheDevice(t *testing.T) {
	cases := map[string]string{
		"ru":         "ru",
		"ru-RS":      "ru",
		"ru_RU":      "ru",
		"en-US":      "en-US",
		"pt-BR":      "pt-BR",
		"es-AR":      "es-419",
		"zh-Hant-TW": "zh-TW",
		"sr-Latn-RS": "sr",
		"iw-IL":      "he",
		"nb-NO":      "no",
		"eo":         "en",
		"mi":         "en",
		"":           "en",
		"C":          "en",
	}
	for device, want := range cases {
		file := &memoryFile{current: stored{values: map[string]any{}}}

		err := createLanguageWriter(file, "en", "en-US", "de", "es", "es-419", "he", "no", "pt", "pt-BR", "ru", "sr", "zh", "zh-TW").Execute(device)

		if err != nil || len(file.writes) != 1 || file.writes[0].JSON != strconv.Quote(want) {
			t.Errorf("a device in %q writes %+v (%v), want %s", device, file.writes, err, want)
		}
	}
}

func TestTheDictationLanguageThePersonChoseStays(t *testing.T) {
	file := &memoryFile{current: stored{values: map[string]any{"app." + languageKey: "ru"}}}

	if err := createLanguageWriter(file, "en", "ru").Execute("en-US"); err != nil {
		t.Fatal(err)
	}

	if len(file.writes) != 0 {
		t.Errorf("the writes are %+v, want none", file.writes)
	}
}

func TestADictationLanguageThatCannotBeReadIsNotWritten(t *testing.T) {
	file := &memoryFile{failure: errRead}

	err := createLanguageWriter(file, "en").Execute("en")

	if err == nil || len(file.writes) != 0 {
		t.Errorf("err = %v and writes %+v, want the reason and nothing written", err, file.writes)
	}
}
