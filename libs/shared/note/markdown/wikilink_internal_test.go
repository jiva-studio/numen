package markdown

import (
	"slices"
	"testing"
)

func TestGetCodeSpansPairsEqualRunsOfBackticks(t *testing.T) {
	for line, want := range map[string][][2]int{
		"`unclosed":         nil,
		"a`":                nil,
		"a `b` c ``d ` e``": {{2, 5}, {8, 17}},
	} {
		if got := getCodeSpans(line); !slices.Equal(got, want) {
			t.Errorf("getCodeSpans(%q) = %v, want %v", line, got, want)
		}
	}
}

func TestFindCodeSpanExcludesTheEndOfTheSpan(t *testing.T) {
	for pos, want := range map[int]bool{1: false, 2: true, 5: false} {
		if _, ok := findCodeSpan([][2]int{{2, 5}}, pos); ok != want {
			t.Errorf("findCodeSpan at %d = %v, want %v", pos, ok, want)
		}
	}
}

func TestHasCodeSpanInFindsASpanThatStartsBetweenThePositions(t *testing.T) {
	for _, c := range []struct {
		span     [2]int
		from, to int
		want     bool
	}{
		{[2]int{2, 5}, 2, 5, false},
		{[2]int{2, 5}, 1, 2, false},
		{[2]int{0, 2}, 0, 3, false},
		{[2]int{2, 5}, 1, 3, true},
	} {
		if got := hasCodeSpanIn([][2]int{c.span}, c.from, c.to); got != c.want {
			t.Errorf("hasCodeSpanIn(%v, %d, %d) = %v, want %v", c.span, c.from, c.to, got, c.want)
		}
	}
}
