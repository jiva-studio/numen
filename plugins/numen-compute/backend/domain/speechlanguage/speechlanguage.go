// Package speechlanguage converts the BCP-47 tag of the language of a speech to the code Deepgram gives it.
package speechlanguage

import (
	"errors"
	"slices"
	"strings"
)

// ErrUnsupported means the Compute server recognizes no speech of the language.
var ErrUnsupported = errors.New("no speech recognition of Numen Compute for this language")

// ListCodes returns the languages Deepgram recognizes. A region it does not tell apart from the language has no code.
func ListCodes() []string {
	return []string{
		"ab", "ady", "af", "ak", "am", "ar", "ar-AE", "ar-DZ", "ar-EG", "ar-IQ", "ar-IR", "ar-JO",
		"ar-KW", "ar-LB", "ar-MA", "ar-PS", "ar-QA", "ar-SA", "ar-SD", "ar-SY", "ar-TD", "ar-TN", "as",
		"az", "be", "bg", "bn", "brx", "bs", "ca", "ckb", "cs", "cy", "da", "dav", "de", "de-AT",
		"de-CH", "dv", "el", "en", "en-AU", "en-GB", "en-IN", "en-NZ", "en-US", "es", "es-419", "et",
		"eu", "fa", "fi", "fr", "fr-CA", "fy", "gl", "gu", "ha", "he", "hi", "hr", "hu", "hy", "id", "is",
		"it", "ja", "ka", "kab", "kbd", "kk", "kln", "kmr", "kn", "ko", "kok",
		"ks", "ky", "lg", "lt", "luo", "lv", "mhr", "mk", "ml", "mn", "mr", "ms", "ne", "nl", "nl-BE", "no", "nr",
		"or", "pa", "pl", "ps", "pt", "pt-BR", "pt-PT", "ro", "ru", "rw", "sat", "sd", "si",
		"sk", "sl", "sq", "sr", "sv", "sw", "ta", "te", "th", "tl", "tn", "tr", "ug",
		"uk", "ur", "uz", "ve", "vi", "yo", "zh", "zh-HK", "zh-TW", "zu",
	}
}

func getOtherNames() map[string]string {
	return map[string]string{"nb": "no", "nn": "no", "zh-Hant": "zh-TW", "yue": "zh-HK"}
}

// GetCode returns the code of the language of the tag: that of the tag itself, or else of the language without its
// region and script. A language Deepgram does not have is ErrUnsupported.
func GetCode(tag string) (string, error) {
	codes, otherNames := ListCodes(), getOtherNames()
	for one := tag; one != ""; {
		if slices.Contains(codes, one) {
			return one, nil
		}
		if code, isNamed := otherNames[one]; isNamed {
			return code, nil
		}
		one = one[:max(strings.LastIndex(one, "-"), 0)]
	}
	return "", ErrUnsupported
}
