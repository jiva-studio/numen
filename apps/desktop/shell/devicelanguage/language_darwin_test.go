package devicelanguage

import "testing"

func TestTheLanguageIsTheFirstPreferredOne(t *testing.T) {
	cases := map[string]string{
		"(\n    \"ru-RS\",\n    \"en-GB\"\n)\n": "ru-RS",
		"(\n    en\n)\n":                        "en",
		"(\n)\n":                                "",
	}
	for listed, want := range cases {
		if got := getFirstLanguage(listed); got != want {
			t.Errorf("the language of %q is %q, want %q", listed, got, want)
		}
	}
}
