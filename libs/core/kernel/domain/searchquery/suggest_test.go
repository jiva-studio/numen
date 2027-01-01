package searchquery

import "testing"

func getSuggestionCatalog() Catalog {
	return Catalog{
		Functions: []Function{
			{Name: "meaning"},
			{Name: "heading"},
			{Name: "top", IsStage: true},
			{Name: "rerank", IsStage: true},
		},
	}
}

func TestSuggestNameFindsAFunctionWithinHalfTheLengthOfTheName(t *testing.T) {
	for name, c := range map[string]struct {
		text   string
		want   string
		wantOK bool
	}{
		"two letters swapped":                  {"meainng", "meaning", true},
		"two letters missing of five":          {"meani", "meaning", true},
		"three letters missing":                {"mean", "", false},
		"a stage is not a function":            {"reran", "", false},
		"more than two changes in a long name": {"xxxxxxxxx", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			if got, ok := SuggestName(c.text, getSuggestionCatalog()); got != c.want || ok != c.wantOK {
				t.Errorf("SuggestName(%s) = (%q, %v), want (%q, %v)", c.text, got, ok, c.want, c.wantOK)
			}
		})
	}
}

func TestSuggestionsRespectTheDistanceBoundaryAndCatalogOrder(t *testing.T) {
	for _, tc := range []struct {
		name  string
		names []string
		want  string
	}{
		{"ab", []string{"ac"}, ""},
		{"abcd", []string{"abxy"}, ""},
		{"abcde", []string{"abcxy"}, "abcxy"},
		{"abcdefghi", []string{"abcxyzghi"}, ""},
		{"sea", []string{"see", "set"}, "see"},
		{"月火水", []string{"火月水"}, "火月水"},
		{"月火", []string{"火月"}, ""},
		{"", []string{"a"}, ""},
	} {
		got, ok := suggestFrom(tc.name, tc.names)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("%q: suggestion = %q, ok = %v, want %q", tc.name, got, ok, tc.want)
		}
	}
}

func TestSuggestStageFindsOnlyAStage(t *testing.T) {
	if got, ok := SuggestStage("reran", getSuggestionCatalog()); !ok || got != "rerank" {
		t.Errorf("SuggestStage(reran) = (%q, %v), want (rerank, true)", got, ok)
	}
	if got, ok := SuggestStage("meainng", getSuggestionCatalog()); ok {
		t.Errorf("SuggestStage(meainng) = (%q, %v), want false", got, ok)
	}
}

func TestGetDistanceCountsASwapAsOneChange(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"", "abc", 3},
		{"abc", "", 3},
		{"ab", "ba", 1},
	} {
		if got := getDistance([]rune(c.a), []rune(c.b)); got != c.want {
			t.Errorf("getDistance(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
