// Package language finds the model of a language named by a BCP-47 tag, and the code that model gives the language.
package language

import (
	"errors"
	"slices"
	"strings"
)

// ErrUnsupported is a language no model of the plugin recognizes.
var ErrUnsupported = errors.New("no speech recognition on this device for this language")

// Detector is the model that finds the speech in a sound. Every recognition reads it.
const Detector = "silero_vad.onnx"

// Language is a language the plugin recognizes. Model is the id the manifest declares the model under, and Code the
// name the model gives the language.
type Language struct {
	Tag   string
	Model string
	Code  string
}

// Find returns the language of the tag, or else that of the tag without its last subtags: en for en-US.
func Find(tag string) (Language, error) {
	languages := slices.Concat(List(), listOtherTags())
	for one := tag; one != ""; one = one[:max(strings.LastIndex(one, "-"), 0)] {
		at := slices.IndexFunc(languages, func(language Language) bool { return strings.EqualFold(language.Tag, one) })
		if at >= 0 {
			return languages[at], nil
		}
	}
	return Language{}, ErrUnsupported
}

// List returns the languages of the plugin, as its manifest declares them. A language several models recognize has one
// model here. A tag names a region or a script only where the model has a code of its own for it.
func List() []Language {
	return slices.Concat(
		[]Language{
			{"af", "nl-sv-no-da-is-af.tzf", "af"},
			{"am", "am.tzf", "am"},
			{"as", "gu-bn-pa-si-or-as.tzf", "as"},
			{"az", "tr-az.tzf", "az"},
			{"ba", "tt-ba.tzf", "ba"},
			{"be", "be.tzf", "be"},
			{"bg", "bg-sr-hr-bs-sl-mk.tzf", "bg"},
			{"bn", "bn.tzf", "bn"},
			{"bs", "bg-sr-hr-bs-sl-mk.tzf", "bs"},
			{"ckb", "ku.tzf", "ku-Sorani"},
			{"cs", "pl-cs-sk.tzf", "cs"},
			{"da", "nl-sv-no-da-is-af.tzf", "da"},
			{"de", "fr-de.tzf", "de"},
			{"el", "el.tzf", "el"},
			{"en", "en-ru-uk.tzf", "en"},
			{"es", "en-es-it-pt.tzf", "es"},
			{"et", "hu-fi-et.tzf", "et"},
			{"fa", "fa.tzf", "fa"},
			{"fi", "hu-fi-et.tzf", "fi"},
			{"fr", "fr-de.tzf", "fr"},
			{"gu", "gu-bn-pa-si-or-as.tzf", "gu"},
			{"he", "he.tzf", "he"},
			{"hi", "hi-mr-ur.tzf", "hi"},
			{"hr", "bg-sr-hr-bs-sl-mk.tzf", "hr"},
			{"hu", "hu-fi-et.tzf", "hu"},
			{"hy", "ka-hy.tzf", "hy"},
			{"id", "id-ms.tzf", "id"},
			{"is", "nl-sv-no-da-is-af.tzf", "is"},
			{"it", "en-es-it-pt.tzf", "it"},
			{"ja", "ja.tzf", "ja"},
			{"ka", "ka-hy.tzf", "ka"},
			{"kk", "kk-ky.tzf", "kk"},
			{"km", "en-km.tzf", "km"},
			{"kmr", "ku.tzf", "ku-Kurmanji"},
			{"kn", "ta-te-kn-ml.tzf", "kn"},
			{"ko", "ko.tzf", "ko"},
			{"ky", "kk-ky.tzf", "ky"},
			{"lo", "th-lo.tzf", "lo"},
			{"lt", "lt-lv.tzf", "lt"},
			{"lv", "lt-lv.tzf", "lv"},
			{"mk", "bg-sr-hr-bs-sl-mk.tzf", "mk"},
			{"ml", "ta-te-kn-ml.tzf", "ml"},
			{"mn", "mn.tzf", "mn"},
			{"mr", "hi-mr-ur.tzf", "mr"},
			{"ms", "id-ms.tzf", "ms"},
			{"my", "my.tzf", "my"},
			{"nb", "nl-sv-no-da-is-af.tzf", "no-Bokmål"},
			{"nl", "nl-sv-no-da-is-af.tzf", "nl"},
			{"nn", "nl-sv-no-da-is-af.tzf", "no-Nynorsk"},
			{"or", "gu-bn-pa-si-or-as.tzf", "or"},
			{"pa", "gu-bn-pa-si-or-as.tzf", "pa"},
			{"pl", "pl-cs-sk.tzf", "pl"},
			{"pt", "en-es-it-pt.tzf", "pt"},
			{"ro", "ro-sq.tzf", "ro"},
			{"ru", "en-ru-uk.tzf", "ru"},
			{"si", "gu-bn-pa-si-or-as.tzf", "si"},
			{"sk", "pl-cs-sk.tzf", "sk"},
			{"sl", "bg-sr-hr-bs-sl-mk.tzf", "sl"},
			{"sq", "ro-sq.tzf", "sq"},
			{"sr", "bg-sr-hr-bs-sl-mk.tzf", "sr"},
			{"sr-Latn", "bg-sr-hr-bs-sl-mk.tzf", "sr_latn"},
			{"sv", "nl-sv-no-da-is-af.tzf", "sv"},
			{"ta", "ta-te-kn-ml.tzf", "ta"},
			{"te", "ta-te-kn-ml.tzf", "te"},
			{"tg", "tg.tzf", "tg"},
			{"th", "th-lo.tzf", "th"},
			{"tk", "tk.tzf", "tk"},
			{"tr", "tr-az.tzf", "tr"},
			{"tt", "tt-ba.tzf", "tt"},
			{"uk", "en-ru-uk.tzf", "uk"},
			{"ur", "hi-mr-ur.tzf", "ur"},
			{"uz", "uz.tzf", "uz-Latn"},
			{"uz-Cyrl", "uz.tzf", "uz-Cyrl"},
			{"vi", "vi.tzf", "vi"},
			{"yue", "yue.tzf", "yue"},
			{"zh", "zh.tzf", "zh-Hans"},
			{"zh-Hant", "zh.tzf", "zh-Hant"},
		},
		listArabic(),
	)
}

// listArabic returns Arabic and the regions the model has a code for, one of its own or one of a group of regions.
func listArabic() []Language {
	codes := [][2]string{
		{"ar", "ar"},
		{"ar-AE", "ar-Gulf"}, {"ar-BH", "ar-Gulf"}, {"ar-KW", "ar-Gulf"}, {"ar-OM", "ar-Gulf"}, {"ar-QA", "ar-Gulf"}, {"ar-SA", "ar-Gulf"},
		{"ar-JO", "ar-Levantine"}, {"ar-LB", "ar-Levantine"}, {"ar-PS", "ar-Levantine"}, {"ar-SY", "ar-Levantine"},
		{"ar-DZ", "ar-DZ"}, {"ar-EG", "ar-EG"}, {"ar-IQ", "ar-IQ"}, {"ar-LY", "ar-LY"}, {"ar-MA", "ar-MA"}, {"ar-MR", "ar-MR"},
		{"ar-SD", "ar-SD"}, {"ar-TN", "ar-TN"}, {"ar-YE", "ar-YE"},
	}
	languages := make([]Language, 0, len(codes))
	for _, one := range codes {
		languages = append(languages, Language{Tag: one[0], Model: "ar.tzf", Code: one[1]})
	}
	return languages
}

// listOtherTags returns the tags other programs give languages of List.
func listOtherTags() []Language {
	return []Language{
		{"ku", "ku.tzf", "ku-Kurmanji"},
		{"no", "nl-sv-no-da-is-af.tzf", "no-Bokmål"},
		{"zh-Hant-HK", "yue.tzf", "yue"},
		{"zh-HK", "yue.tzf", "yue"},
		{"zh-TW", "zh.tzf", "zh-Hant"},
	}
}
