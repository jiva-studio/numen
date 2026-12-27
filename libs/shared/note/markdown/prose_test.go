package markdown

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// A wikilink inside a code fence is an example of a link, not one, and a note
// moving somewhere else leaves it as it was written.
func TestProseInsideAFenceIsNotPointedAnywhere(t *testing.T) {
	raw := "---\nid: 01J8\n---\n" +
		"A mention of [[Old]].\n" +
		"\n" +
		"```\n" +
		"[[Old]]\n" +
		"```\n" +
		"\n" +
		"~~~\n" +
		"```\n" +
		"[[Old]]\n" +
		"~~~\n" +
		"\n" +
		"And [[Old|the old one]] again.\n"

	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	moved, err := d.RedirectProse(domain.ParseAddress("Old"), "New")
	if err != nil {
		t.Fatalf("point prose: %v", err)
	}
	if moved != 2 {
		t.Errorf("moved = %d, want 2", moved)
	}

	want := "---\nid: 01J8\n---\n" +
		"A mention of [[New]].\n" +
		"\n" +
		"```\n" +
		"[[Old]]\n" +
		"```\n" +
		"\n" +
		"~~~\n" +
		"```\n" +
		"[[Old]]\n" +
		"~~~\n" +
		"\n" +
		"And [[New|the old one]] again.\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("a move rewrote a link that is not one\n want %q\n  got %q", want, got)
	}
}

// A fence opened with tildes is closed by tildes. Backticks inside it are the
// text of the example.
func TestBackticksInsideATildeFenceAreNotAFence(t *testing.T) {
	body := []byte("~~~\n```\n[[Inside]]\n~~~\n\n[[Outside]]\n")
	links := getBodyLinks(body)
	if len(links) != 1 || links[0].Target.Value != "Outside" {
		t.Errorf("links = %v", links)
	}
	if got := findHeadings([]byte("~~~\n```\n# Inside\n~~~\n\n# Outside\n")); len(got) != 1 || got[0].Text != "Outside" {
		t.Errorf("headings = %v", got)
	}
}

func TestRedirectProseChangesEveryMatchingLinkOnALine(t *testing.T) {
	d := OpenBody([]byte("[[Old]] and [[Other]] then [[Old#sec|alias]]\n[[Old|lbl]]"))
	moved, err := d.RedirectProse(domain.ParseAddress("Old"), "New")
	if err != nil || moved != 3 {
		t.Fatalf("RedirectProse = %d, %v", moved, err)
	}
	if got := d.Body(); got != "[[New]] and [[Other]] then [[New#sec|alias]]\n[[New|lbl]]" {
		t.Errorf("got %q", got)
	}
}

func TestGetWikilinkSuffixStartsAtTheAliasOrTheFragment(t *testing.T) {
	for _, suffix := range []string{"|alias", "#frag"} {
		if got := getWikilinkSuffix(suffix); got != suffix {
			t.Errorf("getWikilinkSuffix(%q) = %q", suffix, got)
		}
	}
}

func TestRedirectProseKeepsALinkInsideALongerFence(t *testing.T) {
	cases := map[string]struct{ raw, want string }{
		"backticks": {
			raw:  "````md\n```\n[[Old]]\n```\n````\n[[Old]]\n",
			want: "````md\n```\n[[Old]]\n```\n````\n[[New]]\n",
		},
		"tildes": {
			raw:  "~~~~md\n~~~\n[[Old]]\n~~~\n~~~~\n[[Old]]\n",
			want: "~~~~md\n~~~\n[[Old]]\n~~~\n~~~~\n[[New]]\n",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			d, err := Open([]byte(c.raw))
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			moved, err := d.RedirectProse(domain.ParseAddress("Old"), "New")
			if err != nil {
				t.Fatalf("point prose: %v", err)
			}
			if got := string(d.Bytes()); moved != 1 || got != c.want {
				t.Errorf("a shorter inner fence closed the example: moved = %d, want 1\n want %q\n  got %q", moved, c.want, got)
			}
		})
	}
}

func TestRedirectProseKeepsALinkInsideAFenceOfAListItem(t *testing.T) {
	cases := map[string]struct{ raw, want string }{
		"item": {
			raw:  "- Example:\n\n    ```\n    [[Old]]\n    ```\n\n[[Old]]\n",
			want: "- Example:\n\n    ```\n    [[Old]]\n    ```\n\n[[New]]\n",
		},
		"parent item": {
			raw:  "- Outer\n  - Inner\n\n  Outer paragraph\n\n    ```\n    [[Old]]\n    ```\n[[Old]]\n",
			want: "- Outer\n  - Inner\n\n  Outer paragraph\n\n    ```\n    [[Old]]\n    ```\n[[New]]\n",
		},
		"compact nested": {
			raw:  "- - Example:\n\n      ```\n      [[Old]]\n      ```\n[[Old]]\n",
			want: "- - Example:\n\n      ```\n      [[Old]]\n      ```\n[[New]]\n",
		},
		"lazy continuation": {
			raw:  "- Example:\ncontinued paragraph\n\n    ```\n    [[Old]]\n    ```\n\n[[Old]]\n",
			want: "- Example:\ncontinued paragraph\n\n    ```\n    [[Old]]\n    ```\n\n[[New]]\n",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			d, err := Open([]byte(c.raw))
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			moved, err := d.RedirectProse(domain.ParseAddress("Old"), "New")
			if err != nil {
				t.Fatalf("point prose: %v", err)
			}
			if got := string(d.Bytes()); moved != 1 || got != c.want {
				t.Errorf("the fence of a list item was read as prose: moved = %d, want 1\n want %q\n  got %q", moved, c.want, got)
			}
		})
	}
}

// A wikilink ends at the first `[` or `]`, so a link pointed at a name holding one
// would be no link; it is left as it was written.
func TestProseIsNotPointedAtANameWithABracket(t *testing.T) {
	for _, to := range []string{"Chapter [1]", "[draft", "draft]"} {
		d := OpenBody([]byte("See [[Old]].\n"))
		moved, err := d.RedirectProse(domain.ParseAddress("Old"), to)
		if err != nil || moved != 0 {
			t.Errorf("RedirectProse to %q = %d, %v", to, moved, err)
		}
		if got := d.Body(); got != "See [[Old]].\n" {
			t.Errorf("the link pointed at %q became %q", to, got)
		}
	}
}

func TestRedirectProseRewritesALinkAfterAListItemFence(t *testing.T) {
	cases := map[string]struct{ raw, want string }{
		"fence closed by the item end": {
			raw:  "- item\n\n  ```\n  code\n\nAfter [[Old]]\n",
			want: "- item\n\n  ```\n  code\n\nAfter [[New]]\n",
		},
		"fence on the first line": {
			raw:  "- ```\n  [[Old]]\n  ```\n[[Old]]\n",
			want: "- ```\n  [[Old]]\n  ```\n[[New]]\n",
		},
		"comment": {
			raw:  "- <!--\n  comment\n  -->\nOutside paragraph\n\n    ```\n\n[[Old]]\n",
			want: "- <!--\n  comment\n  -->\nOutside paragraph\n\n    ```\n\n[[New]]\n",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			d, err := Open([]byte(c.raw))
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			moved, err := d.RedirectProse(domain.ParseAddress("Old"), "New")
			if err != nil {
				t.Fatalf("point prose: %v", err)
			}
			if got := string(d.Bytes()); moved != 1 || got != c.want {
				t.Errorf("the fence of the list item hid or exposed the wrong link: moved = %d, want 1\n want %q\n  got %q", moved, c.want, got)
			}
		})
	}
}

func TestRedirectProseKeepsALinkInsideAFenceOfABlockQuote(t *testing.T) {
	raw := "> ```\n> [[Old]]\n> ```\n[[Old]]\n"
	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	moved, err := d.RedirectProse(domain.ParseAddress("Old"), "New")
	if err != nil {
		t.Fatalf("point prose: %v", err)
	}
	if want, got := "> ```\n> [[Old]]\n> ```\n[[New]]\n", string(d.Bytes()); moved != 1 || got != want {
		t.Errorf("the fence of a block quote was read as prose: moved = %d, want 1\n want %q\n  got %q", moved, want, got)
	}
}
