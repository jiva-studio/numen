package notescore_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/notescore"
)

func TestParseQueryIsEmpty(t *testing.T) {
	if !notescore.ParseQuery("").IsEmpty() {
		t.Fatal("empty input must produce empty query")
	}
	if !notescore.ParseQuery("   \t\n  ").IsEmpty() {
		t.Fatal("whitespace input must produce empty query")
	}
	if notescore.ParseQuery("  Hello World ").IsEmpty() {
		t.Fatal("non-empty input must not be empty")
	}
}

func TestGetLimit(t *testing.T) {
	cases := []struct {
		name string
		in   int
		want int
	}{
		{name: "negative uses default", in: -5, want: 20},
		{name: "zero uses default", in: 0, want: 20},
		{name: "one stays one", in: 1, want: 1},
		{name: "mid value stays", in: 42, want: 42},
		{name: "max value stays", in: 100, want: 100},
		{name: "above max clamps", in: 101, want: 100},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := notescore.GetLimit(tc.in); got != tc.want {
				t.Fatalf("GetLimit(%d) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}

func TestQueryScoreName(t *testing.T) {
	cases := []struct {
		name  string
		query string
		title string
		path  string
		want  int
	}{
		{
			name:  "no match scores zero",
			query: "alpha beta",
			title: "gamma",
			path:  "notes/delta.md",
			want:  0,
		},
		{
			name:  "phrase in title only with short words",
			query: "a b",
			title: "A B",
			path:  "notes/other.md",
			want:  100,
		},
		{
			name:  "phrase in path only with short words",
			query: "a b",
			title: "Other",
			path:  "notes/a b.md",
			want:  50,
		},
		{
			name:  "single word in title only",
			query: "alpha beta",
			title: "About Alpha",
			path:  "notes/other.md",
			want:  25,
		},
		{
			name:  "second word in path only",
			query: "alpha beta",
			title: "Other",
			path:  "notes/beta.md",
			want:  15,
		},
		{
			name:  "short word skipped while two-letter word scored",
			query: "x yy",
			title: "x yy",
			path:  "notes/other.md",
			want:  125,
		},
		{
			name:  "full phrase and words in both title and path",
			query: "alpha beta",
			title: "ALPHA BETA",
			path:  "notes/alpha beta.md",
			want:  230,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := notescore.ParseQuery(tc.query)
			if got := q.ScoreName(tc.title, tc.path); got != tc.want {
				t.Fatalf("ScoreName(%q, %q) for %q = %d, want %d", tc.title, tc.path, tc.query, got, tc.want)
			}
		})
	}
}

func TestQueryScoreText(t *testing.T) {
	cases := []struct {
		name        string
		query       string
		text        string
		body        string
		wantScore   int
		wantSnippet string
		wantLine    int
	}{
		{
			name:        "no match",
			query:       "alpha beta",
			text:        "gamma delta",
			body:        "gamma\ndelta",
			wantScore:   0,
			wantSnippet: "",
			wantLine:    0,
		},
		{
			name:        "phrase only with single-letter words",
			query:       "a b",
			text:        "A B",
			body:        "  A B  ",
			wantScore:   40,
			wantSnippet: "A B",
			wantLine:    1,
		},
		{
			name:        "word match skips single-letter words and keeps first matching line",
			query:       "x yy zz",
			text:        "x zz",
			body:        "intro\n  zz first  \n  yy second  ",
			wantScore:   10,
			wantSnippet: "zz first",
			wantLine:    2,
		},
		{
			name:        "phrase line overrides earlier word line",
			query:       "alpha beta",
			text:        "alpha only and alpha beta",
			body:        "  alpha only  \n  alpha beta phrase  ",
			wantScore:   60,
			wantSnippet: "alpha beta phrase",
			wantLine:    2,
		},
		{
			name:        "single-letter word does not produce word snippet",
			query:       "a zz",
			text:        "just a",
			body:        "just a\nnothing here",
			wantScore:   0,
			wantSnippet: "",
			wantLine:    0,
		},
		{
			name:        "second word matches snippet when first is absent",
			query:       "alpha beta",
			text:        "only beta",
			body:        "intro\n  only beta  ",
			wantScore:   10,
			wantSnippet: "only beta",
			wantLine:    2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := notescore.ParseQuery(tc.query)
			gotScore, gotSnippet, gotLine := q.ScoreText(tc.text, tc.body)
			if gotScore != tc.wantScore || gotSnippet != tc.wantSnippet || gotLine != tc.wantLine {
				t.Fatalf(
					"ScoreText = (%d, %q, %d), want (%d, %q, %d)",
					gotScore, gotSnippet, gotLine,
					tc.wantScore, tc.wantSnippet, tc.wantLine,
				)
			}
		})
	}
}
