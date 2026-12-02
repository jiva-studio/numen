package domain_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestARoleWithNoDecisionIsNotActedOn(t *testing.T) {
	for _, role := range []domain.LinkRole{
		domain.RoleParent, domain.RoleChild, domain.RoleJump, domain.RoleRef, domain.RoleAttachment,
	} {
		if !domain.IsKnownRole(role) {
			t.Errorf("%q is not acted on", role)
		}
	}
	for _, role := range []domain.LinkRole{"", "PARENT", "sibling", "see-also"} {
		if domain.IsKnownRole(role) {
			t.Errorf("%q is acted on", role)
		}
	}
}

// The addresses in a note travel on the wire as they were written, so the
// window reads them too. Both read this one corpus, and neither owns it.
const corpus = "../../protocol/testdata/addresses.json"

type written struct {
	Written string `json:"written"`
	Scheme  string `json:"scheme"`
	Value   string `json:"value"`
}

// A title may contain a colon, and an alias and a fragment are not part of
// where a link points; only an explicitly written scheme distinguishes any of
// them.
func TestAnAddressIsReadTheWayTheSchemaReturnsItIs(t *testing.T) {
	raw, err := os.ReadFile(corpus)
	if err != nil {
		t.Fatal(err)
	}
	var cases []written
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("the corpus is empty")
	}

	for _, one := range cases {
		want := domain.Address{Scheme: one.Scheme, Value: one.Value}
		if got := domain.ParseAddress(one.Written); got != want {
			t.Errorf("%q read as %v, want %v", one.Written, got, want)
		}
	}
}

func TestAnAddressReturnsItselfBackTheWayItIsSaved(t *testing.T) {
	raw := "note://01ABC"
	if got := domain.ParseAddress(raw).String(); got != raw {
		t.Errorf("got %q", got)
	}
}

// A name that cannot be written as an address is reached by its identifier or
// not at all.
func TestANameIsReachableOrItIsNot(t *testing.T) {
	for _, name := range []string{"Entropy", "Lecture 3: entropy", "Zoë Brontë", "Холм"} {
		if !domain.IsNameable(name) {
			t.Errorf("%q cannot be reached", name)
		}
	}
	// `#` starts a fragment, `|` an alias, `://` a scheme and `]]` ends a
	// wikilink: each is read as punctuation of the link.
	for _, name := range []string{
		"",
		" Entropy",
		"Entropy ",
		"Entropy\n",
		"a|b",
		"a#b",
		"a[[b",
		"a]]b",
		"note://01ABC",
	} {
		if domain.IsNameable(name) {
			t.Errorf("%q is said to be reachable", name)
		}
	}
}

// An identifier names one note in the world, so a link may cross a boundary the
// person put there.
func TestALinkReturnsWhichVaultItLandedIn(t *testing.T) {
	here := domain.ResolvedLink{ToVault: "one"}
	if vault, crossed := here.ResolveVault("one"); vault != "one" || crossed {
		t.Errorf("got %q, crossed %v", vault, crossed)
	}
	unsaid := domain.ResolvedLink{}
	if vault, crossed := unsaid.ResolveVault("one"); vault != "one" || crossed {
		t.Errorf("got %q, crossed %v", vault, crossed)
	}
	resolvedLink := domain.ResolvedLink{ToVault: "two"}
	if vault, crossed := resolvedLink.ResolveVault("one"); vault != "two" || !crossed {
		t.Errorf("got %q, crossed %v", vault, crossed)
	}
}

// Only letters, digits, `+`, `-` and `.` make a scheme; anything else in front
// of `://` is a name that carries a colon of its own.
func TestOnlyASavedSchemeIsReadAsOne(t *testing.T) {
	for _, scheme := range []string{"a", "z", "A", "Z", "0", "9", "+", "-", ".", "az09AZ", "a+b-c.d", "x9", "9x"} {
		got := domain.ParseAddress(scheme + "://v")
		if got != (domain.Address{Scheme: scheme, Value: "v"}) {
			t.Errorf("%q is not read as a scheme: %+v", scheme, got)
		}
	}
	for _, scheme := range []string{
		"`", "{", "@", "[", "/", ":", "*", ",", "_", "é", "Я",
		"a_", "_a", "a b", "ab!", "!ab", "ab{", "a`b", "a@b", "a[b", "a/b", "a:b", "a*b", "a,b",
	} {
		content := scheme + "://v"
		got := domain.ParseAddress(content)
		if got != (domain.Address{Scheme: domain.SchemeName, Value: content}) {
			t.Errorf("%q is read as %+v", content, got)
		}
	}
}

func TestANameContainingALineBreakOrNothingIsNotReachable(t *testing.T) {
	for _, name := range []string{"a\nb", "a\rb", "\n", "\r", ""} {
		if domain.IsNameable(name) {
			t.Errorf("%q is said to be reachable", name)
		}
	}
}

func TestDedupeLinksKeepsTheLinkWithARoleOverAMention(t *testing.T) {
	mention := domain.ResolvedLink{Link: domain.Link{Role: domain.RoleRef}, To: "b.md"}
	parent := domain.ResolvedLink{Link: domain.Link{Role: domain.RoleParent}, To: "b.md"}

	got := domain.DedupeLinks([]domain.ResolvedLink{mention, parent, mention})

	if len(got) != 1 || got[0].Role != domain.RoleParent {
		t.Fatalf("got %+v, want the parent link only", got)
	}
}

func TestDedupeLinksKeysAnUnresolvedLinkByItsTarget(t *testing.T) {
	a := domain.ResolvedLink{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "a"}}}
	b := domain.ResolvedLink{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "b"}}}

	got := domain.DedupeLinks([]domain.ResolvedLink{a, b, a})

	if len(got) != 2 || got[0].Target.Value != "a" || got[1].Target.Value != "b" {
		t.Fatalf("got %+v, want a then b", got)
	}
}

func TestDedupeLinksOrdersByFirstOccurrence(t *testing.T) {
	var in []domain.ResolvedLink
	for _, to := range []string{"c.md", "a.md", "b.md", "a.md"} {
		in = append(in, domain.ResolvedLink{To: to})
	}

	got := domain.DedupeLinks(in)

	var order []string
	for _, l := range got {
		order = append(order, l.To)
	}
	if want := "c.md a.md b.md"; strings.Join(order, " ") != want {
		t.Fatalf("got %v, want %s", order, want)
	}
}
