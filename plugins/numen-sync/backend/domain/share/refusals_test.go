package share_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
)

func TestGetRotationPendingText_FitsTheLimitAndNamesTheFirstFolder(t *testing.T) {
	t.Parallel()
	const limit = 120
	long := strings.Repeat("Огород ", 20)
	for name, tc := range map[string]struct {
		folders []string
		want    string
	}{
		"one folder":  {folders: []string{"Food"}, want: `The shared folder "Food" needs a new key before notes are sent; the next sync tries again`},
		"two folders": {folders: []string{"Food", "Beds"}, want: `The shared folders "Food", "Beds" need a new key before notes are sent; the next sync tries again`},
		"a long name": {folders: []string{long}, want: `The shared folder "Огород Огород Огород Огород Огород…" needs a new key before notes are sent; the next sync tries again`},
		"a long name and others": {
			folders: []string{long, "Food", "Beds"},
			want:    `The shared folder "Огород Огород Огород Ого…" and 2 more need a new key before notes are sent; the next sync tries again`,
		},
		"many short names": {
			folders: []string{"Food", "Beds", "Seeds", "Tools", "Plans", "Birds"},
			want:    `The shared folder "Food" and 5 more need a new key before notes are sent; the next sync tries again`,
		},
	} {
		got := share.GetRotationPendingText(tc.folders, limit)
		if got != tc.want {
			t.Errorf("%s: text = %q, want %q", name, got, tc.want)
		}
		if count := utf8.RuneCountInString(got); count > limit {
			t.Errorf("%s: %d characters, want at most %d", name, count, limit)
		}
	}
	if got := share.GetRotationPendingText([]string{strings.Repeat("\x01", 100)}, limit); utf8.RuneCountInString(got) > limit {
		t.Errorf("a name of escaped characters: %q is too long", got)
	}
}
