package markdown

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// One line holding several keys means the span of any of them is the span of
// all of them, so a write meant for one would take the rest with it.
func TestFrontmatterOnOneLineIsRefusedInsteadOfMangled(t *testing.T) {
	raw := "---\n{title: T, id: b}\n---\nbody\n"

	// Reading it is fine; only changing it fails.
	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := d.Frontmatter().SetIdentifier("01J8"); !errors.Is(err, ErrInline) {
		t.Errorf("want ErrInline, got %v", err)
	}
	if err := d.Links().Add(domain.Link{
		Target: domain.ParseAddress("B"), Role: domain.RoleJump,
	}); !errors.Is(err, ErrInline) {
		t.Errorf("want ErrInline from AddLink, got %v", err)
	}
	if got := string(d.Bytes()); got != raw {
		t.Errorf("a failed write changed the note\n want %q\n  got %q", raw, got)
	}
}

// A value written on one line occupies its key's own lines, so a key beside it
// is written as usual. An entry of that value is what cannot be replaced on its
// own.
func TestAValueOnOneLinePreservesTheKeysAroundItWritable(t *testing.T) {
	raw := "---\nlinks: [{to: A, role: jump}]\nlight_days: [sat]\n---\nbody\n"

	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := d.Frontmatter().SetIdentifier("01J8"); err != nil {
		t.Errorf("write: %v", err)
	}
	if err := d.Links().Add(domain.Link{
		Target: domain.ParseAddress("B"), Role: domain.RoleJump,
	}); !errors.Is(err, ErrInline) {
		t.Errorf("want ErrInline from AddLink, got %v", err)
	}

	got := string(d.Bytes())
	for _, want := range []string{"links: [{to: A, role: jump}]", "light_days: [sat]", "id: 01J8"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in the note:\n%s", want, got)
		}
	}
	if _, err := Open([]byte(got)); err != nil {
		t.Errorf("the note stopped being readable: %v", err)
	}
}

// A file may have almost any name; a link address may not. A note whose name
// no link can express stays unreached by links, and no link is rewritten to
// point at it.
func TestANameNoAddressCanSpellIsNotSavedIn(t *testing.T) {
	for _, name := range []string{"#tag", "multi\nline", "a|b", "note://x", "ends]]"} {
		t.Run(name, func(t *testing.T) {
			raw := "---\nlinks:\n  - to: notes/Old\n    role: parent\n---\nsee [[notes/Old]]\n"
			d, err := Open([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			from := domain.ParseAddress("notes/Old")
			inBlock, err := d.Links().Redirect(from, name)
			if err != nil {
				t.Fatalf("point links: %v", err)
			}
			inProse, err := d.RedirectProse(from, name)
			if err != nil {
				t.Fatalf("point prose: %v", err)
			}
			if inBlock != 0 || inProse != 0 {
				t.Errorf("a name no link can spell was written in anyway:\n%s", d.Bytes())
			}
			if got := string(d.Bytes()); got != raw {
				t.Errorf("the note changed\n want %q\n  got %q", raw, got)
			}
		})
	}
}

// A file that opens the block and never closes it is frontmatter with a
// missing line. Writing a key would add a second block above it and turn its
// keys into prose.
func TestANoteWithAnUnclosedBlockRejectsAFrontmatterWrite(t *testing.T) {
	raw := "---\ntitle: theirs\n"
	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("reading it is still fine: %v", err)
	}
	target := domain.ParseAddress("A")
	for name, write := range map[string]func() (int, error){
		"the identifier": func() (int, error) { return 0, d.Frontmatter().SetIdentifier("01J8") },
		"a link": func() (int, error) {
			return 0, d.Links().Set(domain.Link{Target: target, Role: domain.RoleRef})
		},
		"a link of a type":  func() (int, error) { return 0, d.Links().SetOfType("preset", target, domain.RoleRef) },
		"a removed link":    func() (int, error) { return d.Links().Remove(domain.LinkKey{Target: target}) },
		"a changed link":    func() (int, error) { return d.Links().Update(target, domain.Link{Role: domain.RoleJump}) },
		"a redirected link": func() (int, error) { return d.Links().Redirect(target, "B") },
	} {
		t.Run(name, func(t *testing.T) {
			if n, err := write(); !errors.Is(err, ErrUnterminated) || n != 0 {
				t.Errorf("the write = (%d, %v), want (0, ErrUnterminated)", n, err)
			}
		})
	}
	if got := string(d.Bytes()); got != raw {
		t.Errorf("the note changed\n want %q\n  got %q", raw, got)
	}
}

// the half-written block, and rewriting the prose's links to a new name
// changes the links inside it.
func TestANoteWithAnUnclosedBlockRejectsABodyWrite(t *testing.T) {
	raw := "---\ntitle: theirs\nlinks:\n  - to: notes/Old\n"
	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("reading it is still fine: %v", err)
	}
	if err := d.SetBody("mine\n"); !errors.Is(err, ErrUnterminated) {
		t.Fatalf("SetBody: want ErrUnterminated, got %v", err)
	}
	if err := d.ReplaceBody(0, 0, "mine\n"); !errors.Is(err, ErrUnterminated) {
		t.Fatalf("ReplaceBody: want ErrUnterminated, got %v", err)
	}
	moved, err := d.RedirectProse(domain.ParseAddress("notes/Old"), "New")
	if !errors.Is(err, ErrUnterminated) {
		t.Fatalf("RedirectProse: want ErrUnterminated, got %v", err)
	}
	if moved != 0 {
		t.Errorf("it moved %d links", moved)
	}
	if got := string(d.Bytes()); got != raw {
		t.Errorf("the note changed\n want %q\n  got %q", raw, got)
	}
}

// A rename rewrites a link whether it is quoted or unquoted.
func TestARenameReachesALinkHoweverItIsQuoted(t *testing.T) {
	for _, one := range []struct {
		name   string
		input  string
		target string
	}{
		{"double quoted brackets", `"[[The far corner]]"`, "[[The far corner]]"},
		{"single quoted brackets", `'[[The far corner]]'`, "[[The far corner]]"},
		{"double quoted path", `"notes/The far corner"`, "notes/The far corner"},
		{"single quoted path", `'notes/The far corner'`, "notes/The far corner"},
		{"plainly written", `notes/The far corner`, "notes/The far corner"},
	} {
		t.Run(one.name, func(t *testing.T) {
			raw := "---\n" +
				"links:\n" +
				"  - to: " + one.input + "   # where it sat\n" +
				"    role: child\n" +
				"---\n" +
				"body\n"

			d, err := Open([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			moved, err := d.Links().Redirect(domain.ParseAddress(one.target), "Marrowfield")
			if err != nil {
				t.Fatalf("point links: %v", err)
			}
			if moved != 1 {
				t.Fatalf("want the link moved, got %d\n%s", moved, d.Bytes())
			}

			got := string(d.Bytes())
			after, err := Open(d.Bytes())
			if err != nil {
				t.Fatalf("the note stopped being readable: %v\n%s", err, got)
			}
			links, err := readLinks(after)
			if err != nil {
				t.Fatalf("links: %v", err)
			}
			if len(links) != 1 || links[0].Target.Value != "Marrowfield" {
				t.Errorf("want the link at Marrowfield, got %+v\n%s", links, got)
			}
			for _, want := range []string{"# where it sat", "role: child\n"} {
				if !strings.Contains(got, want) {
					t.Errorf("lost %q from\n%s", want, got)
				}
			}
			if strings.Contains(got, "corner") {
				t.Errorf("the old address is still written:\n%s", got)
			}
		})
	}
}

// A quote inside a quoted name is written the way that quoting writes one, and
// the span has to end at the quote that closes the scalar and not at that one.
func TestARenameReadsPastAQuoteInsideTheName(t *testing.T) {
	for _, one := range []struct {
		name    string
		content string
		target  string
	}{
		{"a doubled quote", `'Alice''s key'`, "Alice's key"},
		{"an escaped quote", `"Alice\"s key"`, `Alice"s key`},
		{"a hash that is not a comment", `"Shed #LXVI"`, "Shed #LXVI"},
	} {
		t.Run(one.name, func(t *testing.T) {
			raw := "---\nlinks:\n  - to: " + one.content + "\n    role: child\n---\nbody\n"
			d, err := Open([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			moved, err := d.Links().Redirect(domain.ParseAddress(one.target), "Marrowfield")
			if err != nil {
				t.Fatalf("point links: %v", err)
			}
			if moved != 1 {
				t.Fatalf("want the link moved, got %d\n%s", moved, d.Bytes())
			}
			after, err := Open(d.Bytes())
			if err != nil {
				t.Fatalf("the note stopped being readable: %v\n%s", err, d.Bytes())
			}
			links, err := readLinks(after)
			if err != nil {
				t.Fatalf("links: %v", err)
			}
			if len(links) != 1 || links[0].Target.Value != "Marrowfield" {
				t.Errorf("want the link at Marrowfield, got %+v\n%s", links, d.Bytes())
			}
		})
	}
}

// A scalar written over lines of its own is not one token on one line. The link
// stays as it was written, and the note is left readable.
func TestARenamePreservesABlockScalarAlone(t *testing.T) {
	raw := "---\nlinks:\n  - to: >-\n      The far corner\n    role: child\n---\nbody\n"
	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	moved, err := d.Links().Redirect(domain.ParseAddress("The far corner"), "Marrowfield")
	if err != nil {
		t.Fatalf("point links: %v", err)
	}
	if moved != 0 {
		t.Fatalf("want nothing moved, got %d\n%s", moved, d.Bytes())
	}
	if got := string(d.Bytes()); got != raw {
		t.Errorf("the note changed\n want %q\n  got %q", raw, got)
	}
}

// How the user writes their own links is preserved: the quotes around the name
// and the brackets inside them stay as written, and a rename changes the name.
func TestARenamePreservesTheNotationItFound(t *testing.T) {
	for _, one := range []struct {
		name  string
		input string
		wants string
	}{
		{"double stays double", `"[[The far corner]]"`, `to: "[[Marrowfield]]"`},
		{"single stays single", `'[[The far corner]]'`, `to: '[[Marrowfield]]'`},
		{"an alias is left standing", `"[[The far corner|him]]"`, `to: "[[Marrowfield|him]]"`},
		{"a place inside is left standing", `"[[The far corner#gate]]"`, `to: "[[Marrowfield#gate]]"`},
		{"a quoted path is repaired by name", `"notes/The far corner"`, `to: "Marrowfield"`},
		{"plainly written stays plain", `The far corner`, `to: Marrowfield`},
	} {
		t.Run(one.name, func(t *testing.T) {
			raw := "---\nlinks:\n  - to: " + one.input + "\n    role: child\n---\nbody\n"
			d, err := Open([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			target := strings.Trim(one.input, `"'`)
			if _, err := d.Links().Redirect(domain.ParseAddress(target), "Marrowfield"); err != nil {
				t.Fatalf("point links: %v", err)
			}

			got := string(d.Bytes())
			if !strings.Contains(got, one.wants) {
				t.Errorf("want %q in\n%s", one.wants, got)
			}
		})
	}
}

// A note names another in one role, so a role written where one already
func TestALinkSavedAgainInAnotherRoleIsRelatedAgain(t *testing.T) {
	raw := "---\n" +
		"links:\n" +
		"  - to: \"[[Entropy]]\"\n" +
		"    role: child\n" +
		"---\n" +
		"body\n"

	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := d.Links().Add(domain.Link{
		Target: domain.Address{Scheme: domain.SchemeName, Value: "Entropy"},
		Role:   domain.RoleParent,
	}); err != nil {
		t.Fatalf("add: %v", err)
	}

	out := string(d.Bytes())
	if strings.Count(out, "to:") != 1 {
		t.Errorf("the note names it twice:\n%s", out)
	}
	if !strings.Contains(out, "role: parent") || strings.Contains(out, "role: child") {
		t.Errorf("it did not take the new role:\n%s", out)
	}
}

// A frontmatter indented from the margin is spliced where its own keys are.
// A line written flush ends the mapping, and every key below it becomes text
// the YAML decoder drops silently, the user's own keys among them.
func TestAKeyIsSavedWhereTheBlocksOwnKeysExist(t *testing.T) {
	raw := "---\n" +
		"  type: preset\n" +
		"  id: 01J8\n" +
		"  minutes_a_day: 20\n" +
		"  color: green\n" +
		"---\n" +
		"body\n"

	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := d.Frontmatter().SetValue("minutes_a_day", 35); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := d.Frontmatter().SetValue("new_a_day", 8); err != nil {
		t.Fatalf("set: %v", err)
	}

	got := string(d.Bytes())
	back := reopen(t, got)
	if id, ok := back.Frontmatter().GetIdentifier(); !ok || id != "01J8" {
		t.Errorf("the note lost its identity: %q %v\n%s", id, ok, got)
	}
	front := Parse(domain.FileStat{Path: "Sanskrit.md"}, []byte(got)).Frontmatter
	want := map[string]any{
		"type": "preset", "id": "01J8", "minutes_a_day": 35, "new_a_day": 8,
		"color": "green",
	}
	if !reflect.DeepEqual(front, want) {
		t.Errorf("frontmatter = %v, want %v\n%s", front, want, got)
	}
}

// A frontmatter carrying an anchor is left alone. Replacing the value the anchor
// relies on leaves the alias pointing at nothing, and the note stops opening at
// all — not the one key, the whole of it.
func TestAnAnchoredFrontmatterIsRefused(t *testing.T) {
	raw := "---\n" +
		"id: 01J8\n" +
		"retention: &target 0.87\n" +
		"mine: *target\n" +
		"---\n" +
		"body\n"

	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	added := domain.Link{
		Target: domain.Address{Scheme: domain.SchemeName, Value: "New"}, Role: domain.RoleChild,
	}
	for name, write := range map[string]func() error{
		"a value":         func() error { return d.Frontmatter().SetValue("retention", 0.9) },
		"the identifier":  func() error { return d.Frontmatter().SetIdentifier("01J9") },
		"the title":       func() error { return d.Frontmatter().SetTitle("Sanskrit") },
		"a mapping":       func() error { return d.Frontmatter().SetMapping("load", []Entry{{Key: "sat", Value: 50}}) },
		"a list":          func() error { return d.Frontmatter().SetList("tags", []string{"study"}) },
		"a link":          func() error { return d.Links().Add(added) },
		"a key not there": func() error { return d.Frontmatter().SetValue("new_a_day", 8) },
		"an empty value":  func() error { return d.Frontmatter().SetScalar("id", "") },
		"the link block": func() error {
			_, err := d.Links().block()
			return err
		},
		"a whole link": func() error { return d.Links().Set(added) },
		"a removed link": func() error {
			_, err := d.Links().Remove(domain.LinkKey{Target: added.Target})
			return err
		},
		"a link of a type": func() error { return d.Links().SetOfType("preset", added.Target, domain.RoleRef) },
		"a changed link": func() error {
			_, err := d.Links().Update(added.Target, domain.Link{Role: domain.RoleJump})
			return err
		},
		"a redirected link": func() error {
			_, err := d.Links().Redirect(added.Target, "B")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := write(); !errors.Is(err, ErrAnchored) {
				t.Fatalf("want ErrAnchored, got %v", err)
			}
		})
	}
	if got := string(d.Bytes()); got != raw {
		t.Errorf("the note was written\n want %q\n  got %q", raw, got)
	}
	if _, err := Open(d.Bytes()); err != nil {
		t.Errorf("the note no longer opens: %v", err)
	}
}

// A comment beside a key belongs to the user, on a key the application owns as
// much as on any other. Every writer preserves it.
func TestAWritePreservesTheCommentAdjacentTheKey(t *testing.T) {
	raw := "---\n" +
		"id: 01J8 # the one it was made with\n" +
		"title: Old # what I called it\n" +
		"minutes_a_day: 20 # twenty is plenty\n" +
		"load: # the week\n" +
		"  sat: 50 # half a Saturday\n" +
		"tags: # what it is about\n" +
		"  - study\n" +
		"---\n" +
		"body\n"

	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := d.Frontmatter().SetIdentifier("01J9"); err != nil {
		t.Fatalf("set identifier: %v", err)
	}
	if err := d.Frontmatter().SetTitle("New"); err != nil {
		t.Fatalf("set title: %v", err)
	}
	if err := d.Frontmatter().SetValue("minutes_a_day", 35); err != nil {
		t.Fatalf("set value: %v", err)
	}
	if err := d.Frontmatter().SetMapping("load", []Entry{{Key: "sat", Value: 20}}); err != nil {
		t.Fatalf("set mapping: %v", err)
	}
	if err := d.Frontmatter().SetList("tags", []string{"study", "grammar"}); err != nil {
		t.Fatalf("set list: %v", err)
	}

	got := string(d.Bytes())
	for _, want := range []string{
		"id: 01J9 # the one it was made with\n",
		"title: New # what I called it\n",
		"minutes_a_day: 35 # twenty is plenty\n",
		"load: # the week\n",
		"sat: 20 # half a Saturday\n",
		"tags: # what it is about\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in\n%s", want, got)
		}
	}
}

// A note names one place under a link type. The entry carrying the type is the
// one that moves, and every other entry comes out as the bytes it went in as.
func TestOneTypeNamesOnePlace(t *testing.T) {
	raw := "---\n" +
		"links:\n" +
		"  - to: Thermodynamics\n" +
		"    role: parent\n" +
		"  - to: Sanskrit   # twenty minutes\n" +
		"    role: ref\n" +
		"    type: preset\n" +
		"    note: as much as I have\n" +
		"---\nbody\n"
	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	if err := d.Links().SetOfType(
		"preset", domain.Address{Scheme: domain.SchemeName, Value: "Slow going"}, domain.RoleRef,
	); err != nil {
		t.Fatalf("set: %v", err)
	}

	got := string(d.Bytes())
	if !strings.Contains(got, "  - to: Thermodynamics\n    role: parent\n") {
		t.Errorf("the other entry was rewritten in\n%s", got)
	}
	if strings.Contains(got, "to: Sanskrit") {
		t.Errorf("the entry still names where it went in\n%s", got)
	}
	if !strings.Contains(got, "to: Slow going") || !strings.Contains(got, "note: as much as I have") {
		t.Errorf("the entry did not move whole in\n%s", got)
	}
	if strings.Count(got, "type: preset") != 1 {
		t.Errorf("the note names more than one place under the type in\n%s", got)
	}
}

// A note naming no place under the type grows an entry for it, and one written
// with no block grows the block too.
func TestAnUnnamedTypeIsSavedIn(t *testing.T) {
	for name, raw := range map[string]string{
		"no block":       "---\ntype: sample\n---\nbody\n",
		"a block":        "---\nlinks:\n  - to: Thermodynamics\n    role: parent\n---\nbody\n",
		"no frontmatter": "body\n",
	} {
		t.Run(name, func(t *testing.T) {
			d, err := Open([]byte(raw))
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			if err := d.Links().SetOfType(
				"preset", domain.Address{Scheme: domain.SchemeName, Value: "Sanskrit"}, domain.RoleRef,
			); err != nil {
				t.Fatalf("set: %v", err)
			}

			n := Parse(domain.FileStat{Path: "samples/Roots.md"}, d.Bytes())
			var named []domain.Link
			for _, link := range n.Links {
				if link.Type == "preset" {
					named = append(named, link)
				}
			}
			if len(named) != 1 {
				t.Fatalf("the note names %d presets:\n%s", len(named), d.Bytes())
			}
			if named[0].Target.Value != "Sanskrit" || named[0].Role != domain.RoleRef {
				t.Errorf("the entry says %+v", named[0])
			}
		})
	}
}

// An empty address takes the entry out, and the block goes with it when it held
// nothing else.
func TestNamingNoPlaceBelowATypeConsumesTheEntryOut(t *testing.T) {
	d, err := Open([]byte(
		"---\ntype: sample\nlinks:\n  - to: Sanskrit\n    role: ref\n    type: preset\n---\nbody\n"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := d.Links().SetOfType("preset", domain.Address{}, domain.RoleRef); err != nil {
		t.Fatalf("set: %v", err)
	}
	if got := string(d.Bytes()); got != "---\ntype: sample\n---\nbody\n" {
		t.Errorf("got %q", got)
	}
}

// An entry carrying a key the application does not own is left as the user
// wrote it, and nothing is written.
func TestAnEntryOfTheTypeCarryingSomebodyElsesKeyIsRefused(t *testing.T) {
	raw := "---\nlinks:\n  - to: Sanskrit\n    role: ref\n    type: preset\n    mine: keep me\n---\nbody\n"
	d, err := Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	err = d.Links().SetOfType(
		"preset", domain.Address{Scheme: domain.SchemeName, Value: "Slow going"}, domain.RoleRef)
	if !errors.Is(err, ErrNotOwned) {
		t.Fatalf("want ErrNotOwned, got %v", err)
	}
	if got := string(d.Bytes()); got != raw {
		t.Errorf("the rejected change was made anyway\n%s", got)
	}
}

// An entry written with no role is not a link, so it is empty under the
// type and is left exactly currently.
func TestAnEntryWithNoRoleIsRemainingWhereItExists(t *testing.T) {
	d, err := Open([]byte(
		"---\nlinks:\n  - to: Sanskrit\n    type: preset\n---\nbody\n"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := d.Links().SetOfType(
		"preset", domain.Address{Scheme: domain.SchemeName, Value: "Slow going"}, domain.RoleRef,
	); err != nil {
		t.Fatalf("set: %v", err)
	}

	got := string(d.Bytes())
	if !strings.Contains(got, "  - to: Sanskrit\n    type: preset\n") {
		t.Errorf("the entry the parser could not read was rewritten in\n%s", got)
	}
	if !strings.Contains(got, "to: Slow going") {
		t.Errorf("the entry was not written in\n%s", got)
	}
}
