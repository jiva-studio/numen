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
	return readTable([][2]string{
		{"am.tzf", "am"},
		{"ar.tzf", "ar ar-AE=ar-Gulf ar-BH=ar-Gulf ar-DZ ar-EG ar-IQ ar-JO=ar-Levantine ar-KW=ar-Gulf " +
			"ar-LB=ar-Levantine ar-LY ar-MA ar-MR ar-OM=ar-Gulf ar-PS=ar-Levantine ar-QA=ar-Gulf " +
			"ar-SA=ar-Gulf ar-SD ar-SY=ar-Levantine ar-TN ar-YE"},
		{"be.tzf", "be"},
		{"bg-sr-hr-bs-sl-mk.tzf", "bg bs hr mk sl sr sr-Latn=sr_latn"},
		{"bn.tzf", "bn"},
		{"el.tzf", "el"},
		{"en-es-it-pt.tzf", "es it pt"},
		{"en-km.tzf", "km"},
		{"en-ru-uk.tzf", "en ru uk"},
		{"fa.tzf", "fa"},
		{"fr-de.tzf", "de fr"},
		{"gu-bn-pa-si-or-as.tzf", "as gu or pa si"},
		{"he.tzf", "he"},
		{"hi-mr-ur.tzf", "hi mr ur"},
		{"hu-fi-et.tzf", "et fi hu"},
		{"id-ms.tzf", "id ms"},
		{"ja.tzf", "ja"},
		{"ka-hy.tzf", "hy ka"},
		{"kk-ky.tzf", "kk ky"},
		{"ko.tzf", "ko"},
		{"ku.tzf", "ckb=ku-Sorani kmr=ku-Kurmanji"},
		{"lt-lv.tzf", "lt lv"},
		{"mn.tzf", "mn"},
		{"my.tzf", "my"},
		{"nl-sv-no-da-is-af.tzf", "af da is nb=no-Bokmål nl nn=no-Nynorsk sv"},
		{"pl-cs-sk.tzf", "cs pl sk"},
		{"ro-sq.tzf", "ro sq"},
		{"ta-te-kn-ml.tzf", "kn ml ta te"},
		{"tg.tzf", "tg"},
		{"th-lo.tzf", "lo th"},
		{"tk.tzf", "tk"},
		{"tr-az.tzf", "az tr"},
		{"tt-ba.tzf", "ba tt"},
		{"uz.tzf", "uz-Cyrl uz=uz-Latn"},
		{"vi.tzf", "vi"},
		{"yue.tzf", "yue"},
		{"zh.tzf", "zh-Hant zh=zh-Hans"},
	})
}

// listOtherTags returns the tags other programs give languages of List.
func listOtherTags() []Language {
	return readTable([][2]string{
		{"ku.tzf", "ku=ku-Kurmanji"},
		{"nl-sv-no-da-is-af.tzf", "no=no-Bokmål"},
		{"yue.tzf", "zh-HK=yue zh-Hant-HK=yue"},
		{"zh.tzf", "zh-TW=zh-Hant"},
	})
}

// readTable reads rows of a model and its languages: each a tag, and after an equals sign the code of the model where
// that is not the tag.
func readTable(rows [][2]string) []Language {
	var languages []Language
	for _, row := range rows {
		for one := range strings.FieldsSeq(row[1]) {
			tag, code, hasCode := strings.Cut(one, "=")
			if !hasCode {
				code = tag
			}
			languages = append(languages, Language{Tag: tag, Model: row[0], Code: code})
		}
	}
	return languages
}
