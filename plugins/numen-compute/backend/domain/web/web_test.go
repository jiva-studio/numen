package web_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/web"
)

func TestASearchKeepsTheQueriesThatHoldText(t *testing.T) {
	search, err := web.NewSearch([]string{" green tea ", "", "  ", "coffee"})

	want := web.Search{Queries: []string{"green tea", "coffee"}, MaxResults: 5, Mode: "fast", MaxTokensPerPage: 256}
	if err != nil || !slices.Equal(search.Queries, want.Queries) || search.MaxResults != want.MaxResults ||
		search.Mode != want.Mode || search.MaxTokensPerPage != want.MaxTokensPerPage {
		t.Errorf("NewSearch = %+v, %v, want %+v", search, err, want)
	}
}

func TestASearchTakesOneToFiveQueries(t *testing.T) {
	for name, test := range map[string]struct {
		queries []string
		want    error
	}{
		"none":  {queries: []string{" "}, want: web.ErrNoQuery},
		"five":  {queries: []string{"a", "b", "c", "d", "e"}, want: nil},
		"six":   {queries: []string{"a", "b", "c", "d", "e", "f"}, want: web.ErrTooManyQueries},
		"empty": {queries: nil, want: web.ErrNoQuery},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := web.NewSearch(test.queries); !errors.Is(err, test.want) {
				t.Errorf("NewSearch(%q) = %v, want %v", test.queries, err, test.want)
			}
		})
	}
}

func TestATextIsCutAtARuneWithAMark(t *testing.T) {
	for name, test := range map[string]struct {
		text, want string
	}{
		"shorter": {text: "чай", want: "чай"},
		"equal":   {text: "чайк", want: "чайк"},
		"longer":  {text: "чайка", want: "чайк\n[truncated]"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := web.CutText(test.text, 4); got != test.want {
				t.Errorf("CutText(%q, 4) = %q, want %q", test.text, got, test.want)
			}
		})
	}
}

func TestAPageAddressMustBeHTTP(t *testing.T) {
	for address, isValid := range map[string]bool{
		" https://example.org/tea ": true,
		"http://example.org":        true,
		"file:///etc/passwd":        false,
		"example.org/tea":           false,
		"https://":                  false,
	} {
		got, err := web.CheckPageAddress(address)
		if (err == nil) != isValid || (isValid && got != strings.TrimSpace(address)) {
			t.Errorf("CheckPageAddress(%q) = %q, %v, want valid %v and trimmed", address, got, err, isValid)
		}
	}
}
