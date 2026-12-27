package vaultconfig

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestOptionsKindClassifiesFilesByExtension(t *testing.T) {
	cases := []struct {
		name string
		want domain.SourceKind
	}{
		{"notes/today.md", domain.KindNote},
		{"notes/TODAY.MD", domain.KindNote},
		{"library/A Book.sample", domain.KindFile},
		{"pictures/cover", domain.KindFile},
	}
	for _, c := range cases {
		if kind := (Options{}).GetKind(c.name); kind != c.want {
			t.Errorf("%s is %q, want %q", c.name, kind, c.want)
		}
	}
}

func TestTheDebounceDelayIsTheConfiguredOneOrTheDefault(t *testing.T) {
	cases := []struct{ configured, want time.Duration }{
		{-time.Millisecond, DefaultDebounceDelay},
		{0, DefaultDebounceDelay},
		{time.Millisecond, time.Millisecond},
		{200 * time.Millisecond, 200 * time.Millisecond},
	}
	for _, c := range cases {
		if delay := (Options{DebounceDelay: c.configured}).GetDebounceDelay(); delay != c.want {
			t.Errorf("a configured delay of %s gives %s, want %s", c.configured, delay, c.want)
		}
	}
}
