package folder

import "testing"

func TestGetMove(t *testing.T) {
	cases := []struct {
		from string
		to   string
		want move
	}{
		{from: "old/a.md", to: "new/a.md", want: move{from: "old", to: "new"}},
		{from: "a/b/sub/c.md", to: "x/y/sub/c.md", want: move{from: "a/b", to: "x/y"}},
		{from: "a/b/c.md", to: "a/d/c.md", want: move{from: "a/b", to: "a/d"}},
		{from: "dir/a.md", to: "a.md", want: move{from: "dir/a.md", to: "a.md"}},
		{from: "old/a.md", to: "new/b.md", want: move{from: "old/a.md", to: "new/b.md"}},
	}
	for _, tc := range cases {
		if got := getMove(tc.from, tc.to); got != tc.want {
			t.Errorf("getMove(%q, %q) = %+v, want %+v", tc.from, tc.to, got, tc.want)
		}
	}
}
