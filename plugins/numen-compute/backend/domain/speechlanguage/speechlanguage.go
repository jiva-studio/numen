// Package speechlanguage converts the BCP-47 tag of the language of a speech to the code Deepgram gives it.
package speechlanguage

import (
	"errors"
	"slices"
	"strings"
)

// ErrUnsupported means the Compute server recognizes no speech of the language.
var ErrUnsupported = errors.New("no speech recognition of Numen Compute for this language")

func listCodes() []string {
	return []string{
		"ab", "ady", "af", "af-ZA", "ak", "am", "ar", "ar-AE", "ar-DZ", "ar-EG", "ar-IQ", "ar-IR", "ar-JO",
		"ar-KW", "ar-LB", "ar-MA", "ar-PS", "ar-QA", "ar-SA", "ar-SD", "ar-SY", "ar-TD", "ar-TN", "as", "as-IN",
		"az", "be", "bg", "bn", "brx", "bs", "ca", "ckb", "cs", "cs-CZ", "cy", "da", "da-DK", "dav", "de", "de-AT",
		"de-CH", "de-DE", "dv", "el", "en", "en-AU", "en-GB", "en-IN", "en-NZ", "en-US", "es", "es-419", "et",
		"eu", "fa", "fi", "fr", "fr-CA", "fy", "gl", "gu", "gu-IN", "ha", "he", "hi", "hr", "hu", "hy", "id", "is",
		"is-IS", "it", "ja", "ka", "kab", "ka-GE", "kbd", "kk", "kk-KZ", "kln", "kmr", "kn", "ko", "kok", "ko-KR",
		"ks", "ky", "lg", "lt", "luo", "lv", "mhr", "mk", "ml", "mn", "mr", "ms", "ne", "nl", "nl-BE", "no", "nr",
		"or", "pa", "pa-IN", "pl", "ps", "ps-AF", "pt", "pt-BR", "pt-PT", "ro", "ru", "rw", "sat", "sd", "si",
		"sk", "sl", "sq", "sr", "sv", "sv-SE", "sw", "ta", "te", "th", "th-TH", "tl", "tn", "tr", "tr-TR", "ug",
		"uk", "ur", "uz", "uz-UZ", "ve", "vi", "yo", "zh", "zh-HK", "zh-TW", "zu",
	}
}

// GetCode returns the code of the language of the tag: that of the tag itself, or else of the language without its
// region and script. A language Deepgram does not have is ErrUnsupported.
func GetCode(tag string) (string, error) {
	codes := listCodes()
	for one := tag; one != ""; {
		if slices.Contains(codes, one) {
			return one, nil
		}
		one = one[:max(strings.LastIndex(one, "-"), 0)]
	}
	return "", ErrUnsupported
}
